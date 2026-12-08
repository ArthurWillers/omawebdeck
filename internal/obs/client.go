package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type AudioInput struct {
	Name  string `json:"name"`
	Muted bool   `json:"muted"`
}

type Status struct {
	ProcessRunning  bool         `json:"process_running"`
	Connected       bool         `json:"connected"`
	WSEnabled       bool         `json:"ws_enabled"`
	CurrentScene    string       `json:"current_scene,omitempty"`
	PreviewScene    string       `json:"preview_scene,omitempty"`
	StudioMode      bool         `json:"studio_mode"`
	Scenes          []string     `json:"scenes,omitempty"`
	VirtualCam      bool         `json:"virtual_cam"`
	Recording       bool         `json:"recording"`
	RecordPaused    bool         `json:"record_paused"`
	RecordTime      string       `json:"record_time,omitempty"`
	Streaming       bool         `json:"streaming"`
	StreamTime      string       `json:"stream_time,omitempty"`
	ReplayAvailable bool         `json:"replay_available"`
	ReplayActive    bool         `json:"replay_active"`
	AudioInputs     []AudioInput `json:"audio_inputs,omitempty"`
	FPS             float64      `json:"fps,omitempty"`
	CPU             float64      `json:"cpu,omitempty"`
	Error           string       `json:"error,omitempty"`
}

type wsConfig struct {
	AuthRequired   bool   `json:"auth_required"`
	ServerEnabled  bool   `json:"server_enabled"`
	ServerPassword string `json:"server_password"`
	ServerPort     int    `json:"server_port"`
}

type Manager struct {
	mu          sync.Mutex
	last        Status
	seq         int64
	launchedPID int
}

func NewManager() *Manager {
	return &Manager{}
}

func readWSConfig() wsConfig {
	cfg := wsConfig{ServerPort: 4455}
	home, err := os.UserHomeDir()
	if err != nil {
		return cfg
	}
	p := filepath.Join(home, ".config", "obs-studio", "plugin_config", "obs-websocket", "config.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.ServerPort <= 0 {
		cfg.ServerPort = 4455
	}
	return cfg
}

func isOBSRunning() bool {
	out, err := exec.Command("pgrep", "-x", "obs").Output()
	if err != nil {
		return false
	}
	for _, pid := range strings.Fields(string(out)) {
		stat, err := os.ReadFile(filepath.Join("/proc", pid, "stat"))
		if err != nil {
			continue
		}
		s := string(stat)
		if idx := strings.LastIndexByte(s, ')'); idx > 0 && idx+2 < len(s) {
			state := s[idx+2]
			if state == 'Z' || state == 'X' {
				continue
			}
		}
		return true
	}
	return false
}

// LaunchOrStop toggles OBS minimized with the OmaWebDeck profile & Virtual Cam.
// Only stops an OBS process that was launched by OmaWebDeck (tracks PID, never pkill).
func (m *Manager) LaunchOrStop() error {
	m.mu.Lock()
	pid := m.launchedPID
	m.mu.Unlock()

	if pid > 0 {
		if proc, err := os.FindProcess(pid); err == nil {
			if err := proc.Signal(syscall.SIGTERM); err == nil {
				return nil
			}
		}
	}
	if isOBSRunning() {
		return fmt.Errorf("OBS is already running externally (not launched by OmaWebDeck)")
	}
	cmd := exec.Command("obs",
		"--profile", "OmaWebDeck",
		"--collection", "OmaWebDeck",
		"--startvirtualcam",
		"--minimize-to-tray",
		"--disable-shutdown-check",
	)
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	m.mu.Lock()
	m.launchedPID = cmd.Process.Pid
	m.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		if m.launchedPID == cmd.Process.Pid {
			m.launchedPID = 0
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *Manager) Status() Status {
	running := isOBSRunning()
	if !running {
		return Status{}
	}
	wsCfg := readWSConfig()
	st := Status{
		ProcessRunning: true,
		WSEnabled:      wsCfg.ServerEnabled,
	}
	if !wsCfg.ServerEnabled {
		st.Error = "Enable obs-websocket in OBS → Tools → WebSocket Server Settings"
		return st
	}

	conn, err := m.dialAndAuth(wsCfg)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	defer conn.Close()
	st.Connected = true

	if res, err := m.call(conn, "GetSceneList", nil); err == nil {
		var d struct {
			Current string `json:"currentProgramSceneName"`
			Scenes  []struct {
				Name string `json:"sceneName"`
			} `json:"scenes"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.CurrentScene = d.Current
			for i := len(d.Scenes) - 1; i >= 0; i-- {
				st.Scenes = append(st.Scenes, d.Scenes[i].Name)
			}
		}
	}

	if res, err := m.call(conn, "GetVirtualCamStatus", nil); err == nil {
		var d struct {
			Active bool `json:"outputActive"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.VirtualCam = d.Active
		}
	}

	if res, err := m.call(conn, "GetRecordStatus", nil); err == nil {
		var d struct {
			Active   bool   `json:"outputActive"`
			Paused   bool   `json:"outputPaused"`
			Timecode string `json:"outputTimecode"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.Recording = d.Active
			st.RecordPaused = d.Paused
			st.RecordTime = trimTimecode(d.Timecode)
		}
	}

	if res, err := m.call(conn, "GetStreamStatus", nil); err == nil {
		var d struct {
			Active   bool   `json:"outputActive"`
			Timecode string `json:"outputTimecode"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.Streaming = d.Active
			st.StreamTime = trimTimecode(d.Timecode)
		}
	}

	if res, err := m.call(conn, "GetStats", nil); err == nil {
		var d struct {
			FPS float64 `json:"activeFps"`
			CPU float64 `json:"cpuUsage"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.FPS = float64(int(d.FPS*10)) / 10
			st.CPU = float64(int(d.CPU*10)) / 10
		}
	}

	if res, err := m.call(conn, "GetStudioModeEnabled", nil); err == nil {
		var d struct {
			Enabled bool `json:"studioModeEnabled"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.StudioMode = d.Enabled
		}
	}
	if st.StudioMode {
		if res, err := m.call(conn, "GetCurrentPreviewScene", nil); err == nil {
			var d struct {
				Current string `json:"currentPreviewSceneName"`
			}
			if json.Unmarshal(res, &d) == nil {
				st.PreviewScene = d.Current
			}
		}
	}

	if res, err := m.call(conn, "GetReplayBufferStatus", nil); err == nil {
		var d struct {
			Active bool `json:"outputActive"`
		}
		if json.Unmarshal(res, &d) == nil {
			st.ReplayAvailable = true
			st.ReplayActive = d.Active
		}
	}

	if res, err := m.call(conn, "GetSpecialInputs", nil); err == nil {
		var d map[string]string
		if json.Unmarshal(res, &d) == nil {
			seen := map[string]bool{}
			for _, key := range []string{"mic1", "mic2", "desktop1", "desktop2", "mic3", "mic4"} {
				name := strings.TrimSpace(d[key])
				if name == "" || seen[name] {
					continue
				}
				seen[name] = true
				if mRes, err := m.call(conn, "GetInputMute", map[string]any{"inputName": name}); err == nil {
					var md struct {
						Muted bool `json:"inputMuted"`
					}
					if json.Unmarshal(mRes, &md) == nil {
						st.AudioInputs = append(st.AudioInputs, AudioInput{Name: name, Muted: md.Muted})
					}
				}
			}
		}
	}
	return st
}

func (m *Manager) Action(action, arg string) error {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "toggle_obs":
		return m.LaunchOrStop()
	}

	wsCfg := readWSConfig()
	conn, err := m.dialAndAuth(wsCfg)
	if err != nil {
		return err
	}
	defer conn.Close()

	switch strings.ToLower(strings.TrimSpace(action)) {
	case "scene":
		_, err = m.call(conn, "SetCurrentProgramScene", map[string]any{"sceneName": arg})
	case "preview_scene":
		_, err = m.call(conn, "SetCurrentPreviewScene", map[string]any{"sceneName": arg})
	case "transition":
		_, err = m.call(conn, "TriggerStudioModeTransition", nil)
	case "toggle_studio":
		if res, gErr := m.call(conn, "GetStudioModeEnabled", nil); gErr == nil {
			var d struct {
				Enabled bool `json:"studioModeEnabled"`
			}
			if json.Unmarshal(res, &d) == nil {
				_, err = m.call(conn, "SetStudioModeEnabled", map[string]any{"studioModeEnabled": !d.Enabled})
			}
		} else {
			err = gErr
		}
	case "toggle_virtualcam":
		_, err = m.call(conn, "ToggleVirtualCam", nil)
	case "toggle_record":
		_, err = m.call(conn, "ToggleRecord", nil)
	case "toggle_pause_record":
		_, err = m.call(conn, "ToggleRecordPause", nil)
	case "toggle_stream":
		_, err = m.call(conn, "ToggleStream", nil)
	case "toggle_replay":
		_, err = m.call(conn, "ToggleReplayBuffer", nil)
	case "save_replay":
		_, err = m.call(conn, "SaveReplayBuffer", nil)
	case "toggle_input_mute":
		_, err = m.call(conn, "ToggleInputMute", map[string]any{"inputName": arg})
	default:
		return fmt.Errorf("unknown obs action %q", action)
	}
	return err
}

func (m *Manager) dialAndAuth(cfg wsConfig) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	url := fmt.Sprintf("ws://127.0.0.1:%d", cfg.ServerPort)
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	if err != nil {
		return nil, fmt.Errorf("obs ws connect: %w", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))

	// 1. Read Hello (op: 0)
	var hello struct {
		Op int `json:"op"`
		D  struct {
			RPCVersion     int `json:"rpcVersion"`
			Authentication *struct {
				Challenge string `json:"challenge"`
				Salt      string `json:"salt"`
			} `json:"authentication"`
		} `json:"d"`
	}
	if err := conn.ReadJSON(&hello); err != nil {
		_ = conn.Close()
		return nil, err
	}

	identD := map[string]any{
		"rpcVersion":         1,
		"eventSubscriptions": 0,
	}
	if hello.D.Authentication != nil && cfg.AuthRequired {
		identD["authentication"] = computeAuth(cfg.ServerPassword, hello.D.Authentication.Salt, hello.D.Authentication.Challenge)
	}

	// 2. Send Identify (op: 1)
	if err := conn.WriteJSON(map[string]any{"op": 1, "d": identD}); err != nil {
		_ = conn.Close()
		return nil, err
	}

	// 3. Read Identified (op: 2)
	var identified struct {
		Op int `json:"op"`
	}
	if err := conn.ReadJSON(&identified); err != nil || identified.Op != 2 {
		_ = conn.Close()
		return nil, fmt.Errorf("obs auth failed")
	}
	return conn, nil
}

func (m *Manager) call(conn *websocket.Conn, reqType string, reqData map[string]any) (json.RawMessage, error) {
	m.mu.Lock()
	m.seq++
	reqID := fmt.Sprintf("owd_%d", m.seq)
	m.mu.Unlock()

	d := map[string]any{
		"requestType": reqType,
		"requestId":   reqID,
	}
	if reqData != nil {
		d["requestData"] = reqData
	}
	if err := conn.WriteJSON(map[string]any{"op": 6, "d": d}); err != nil {
		return nil, err
	}

	for {
		_ = conn.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
		var resp struct {
			Op int `json:"op"`
			D  struct {
				RequestID     string `json:"requestId"`
				RequestStatus struct {
					Result  bool   `json:"result"`
					Code    int    `json:"code"`
					Comment string `json:"comment"`
				} `json:"requestStatus"`
				ResponseData json.RawMessage `json:"responseData"`
			} `json:"d"`
		}
		if err := conn.ReadJSON(&resp); err != nil {
			return nil, err
		}
		if resp.Op == 7 && resp.D.RequestID == reqID {
			if !resp.D.RequestStatus.Result {
				return nil, fmt.Errorf("obs %s failed (%d): %s", reqType, resp.D.RequestStatus.Code, resp.D.RequestStatus.Comment)
			}
			return resp.D.ResponseData, nil
		}
	}
}

func computeAuth(password, salt, challenge string) string {
	h1 := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(h1[:])
	h2 := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(h2[:])
}

func trimTimecode(tc string) string {
	if i := strings.IndexByte(tc, '.'); i > 0 {
		return tc[:i]
	}
	return tc
}
