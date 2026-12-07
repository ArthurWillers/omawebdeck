package discord

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avw/omawebdeck/internal/config"
)

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
)

type VoiceParticipant struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Nick     string `json:"nick"`
	Avatar   string `json:"avatar,omitempty"`
	Speaking bool   `json:"speaking"`
	Mute     bool   `json:"mute"`
	Deaf     bool   `json:"deaf"`
}

type Status struct {
	Configured  bool               `json:"configured"`
	Running     bool               `json:"running"`
	Connected   bool               `json:"connected"`
	ChannelID   string             `json:"channel_id,omitempty"`
	ChannelName string             `json:"channel_name,omitempty"`
	SelfMute    bool               `json:"self_mute"`
	SelfDeaf    bool               `json:"self_deaf"`
	Members     []VoiceParticipant `json:"members,omitempty"`
	Error       string             `json:"error,omitempty"`
}

type tokenCache struct {
	ClientID    string `json:"client_id"`
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
}

type rpcPacket struct {
	Cmd   string          `json:"cmd,omitempty"`
	Evt   string          `json:"evt,omitempty"`
	Args  json.RawMessage `json:"args,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	Nonce string          `json:"nonce,omitempty"`
}

type Manager struct {
	cfgStore *config.Store
	onChange func(Status)

	mu        sync.Mutex
	conn      net.Conn
	writeMu   sync.Mutex
	status    Status
	members   map[string]VoiceParticipant
	subChanID string
	seq       int64
}

func NewManager(cfgStore *config.Store) *Manager {
	return &Manager{
		cfgStore: cfgStore,
		members:  make(map[string]VoiceParticipant),
	}
}

func (m *Manager) OnChange(fn func(Status)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Manager) snapshotLocked() Status {
	st := m.status
	if len(m.members) > 0 {
		list := make([]VoiceParticipant, 0, len(m.members))
		for _, p := range m.members {
			list = append(list, p)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Speaking != list[j].Speaking {
				return list[i].Speaking
			}
			return strings.ToLower(list[i].Nick) < strings.ToLower(list[j].Nick)
		})
		st.Members = list
	}
	return st
}

func (m *Manager) emit() {
	m.mu.Lock()
	fn := m.onChange
	st := m.snapshotLocked()
	m.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}

func (m *Manager) Run(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	for {
		cfg := m.cfgStore.Get().Discord
		if !cfg.Enabled || strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
			m.setOffline(false, findIPCSocket() != "", "")
		} else {
			sock := findIPCSocket()
			if sock == "" {
				m.setOffline(true, false, "")
			} else {
				_ = m.runSession(ctx, sock, cfg)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Manager) setOffline(configured, running bool, errMsg string) {
	m.mu.Lock()
	changed := m.status.Configured != configured ||
		m.status.Running != running ||
		m.status.Connected ||
		m.status.Error != errMsg
	m.status = Status{
		Configured: configured,
		Running:    running,
		Connected:  false,
		Error:      errMsg,
	}
	m.members = make(map[string]VoiceParticipant)
	m.subChanID = ""
	m.mu.Unlock()
	if changed {
		m.emit()
	}
}

func findIPCSocket() string {
	dirs := []string{os.Getenv("XDG_RUNTIME_DIR"), os.TempDir()}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		for i := 0; i < 10; i++ {
			p := filepath.Join(d, fmt.Sprintf("discord-ipc-%d", i))
			if st, err := os.Stat(p); err == nil && st.Mode()&os.ModeSocket != 0 {
				return p
			}
		}
	}
	return ""
}

func tokenPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "omawebdeck", "discord_token.json")
}

func loadToken(clientID string) string {
	raw, err := os.ReadFile(tokenPath())
	if err != nil {
		return ""
	}
	var tc tokenCache
	if json.Unmarshal(raw, &tc) != nil {
		return ""
	}
	if tc.ClientID != clientID || tc.AccessToken == "" {
		return ""
	}
	if tc.ExpiresAt > 0 && time.Now().Unix() >= tc.ExpiresAt-60 {
		return ""
	}
	return tc.AccessToken
}

func saveToken(clientID, tok string, expiresIn int64) {
	p := tokenPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	tc := tokenCache{
		ClientID:    clientID,
		AccessToken: tok,
		ExpiresAt:   time.Now().Unix() + expiresIn,
	}
	if data, err := json.MarshalIndent(tc, "", "  "); err == nil {
		_ = os.WriteFile(p, data, 0o600)
	}
}

func clearToken() {
	_ = os.Remove(tokenPath())
}

func exchangeCode(ctx context.Context, clientID, clientSecret, code string) (string, int64, error) {
	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {"http://127.0.0.1"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://discord.com/api/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", 0, err
	}
	if resp.StatusCode >= 300 || body.AccessToken == "" {
		if body.ErrorDesc != "" {
			return "", 0, errors.New(body.ErrorDesc)
		}
		return "", 0, fmt.Errorf("oauth token HTTP %d (%s)", resp.StatusCode, body.Error)
	}
	return body.AccessToken, body.ExpiresIn, nil
}

func (m *Manager) nextNonce() string {
	m.mu.Lock()
	m.seq++
	n := strconv.FormatInt(m.seq, 10)
	m.mu.Unlock()
	return n
}

func (m *Manager) writeIPC(conn net.Conn, op uint32, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[0:4], op)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(data)))

	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write(hdr[:]); err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}

func readIPC(conn net.Conn) (uint32, rpcPacket, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return 0, rpcPacket{}, err
	}
	op := binary.LittleEndian.Uint32(hdr[0:4])
	length := binary.LittleEndian.Uint32(hdr[4:8])
	if length > 4*1024*1024 {
		return op, rpcPacket{}, errors.New("ipc frame too large")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return op, rpcPacket{}, err
	}
	var pkt rpcPacket
	if err := json.Unmarshal(buf, &pkt); err != nil {
		return op, pkt, err
	}
	return op, pkt, nil
}

func (m *Manager) sendCmd(conn net.Conn, cmd string, args any) error {
	var rawArgs json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return err
		}
		rawArgs = b
	}
	return m.writeIPC(conn, opFrame, map[string]any{
		"cmd":   cmd,
		"args":  rawArgs,
		"nonce": m.nextNonce(),
	})
}

func (m *Manager) subscribe(conn net.Conn, evt string, args any) error {
	var rawArgs json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return err
		}
		rawArgs = b
	}
	return m.writeIPC(conn, opFrame, map[string]any{
		"cmd":   "SUBSCRIBE",
		"evt":   evt,
		"args":  rawArgs,
		"nonce": m.nextNonce(),
	})
}

func (m *Manager) unsubscribe(conn net.Conn, evt string, args any) error {
	var rawArgs json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return err
		}
		rawArgs = b
	}
	return m.writeIPC(conn, opFrame, map[string]any{
		"cmd":   "UNSUBSCRIBE",
		"evt":   evt,
		"args":  rawArgs,
		"nonce": m.nextNonce(),
	})
}

func (m *Manager) ToggleMute() error {
	m.mu.Lock()
	conn := m.conn
	mute := !m.status.SelfMute
	m.mu.Unlock()
	if conn == nil {
		return errors.New("discord not connected")
	}
	return m.sendCmd(conn, "SET_VOICE_SETTINGS", map[string]any{"mute": mute})
}

func (m *Manager) ToggleDeaf() error {
	m.mu.Lock()
	conn := m.conn
	deaf := !m.status.SelfDeaf
	m.mu.Unlock()
	if conn == nil {
		return errors.New("discord not connected")
	}
	return m.sendCmd(conn, "SET_VOICE_SETTINGS", map[string]any{"deaf": deaf})
}

func (m *Manager) runSession(ctx context.Context, sock string, cfg config.DiscordConfig) error {
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		m.setOffline(true, true, err.Error())
		return err
	}
	defer func() {
		m.mu.Lock()
		if m.conn == conn {
			m.conn = nil
		}
		m.mu.Unlock()
		_ = conn.Close()
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	if err := m.writeIPC(conn, opHandshake, map[string]any{
		"v":         1,
		"client_id": cfg.ClientID,
	}); err != nil {
		m.setOffline(true, true, err.Error())
		return err
	}

	// Wait for READY frame
	_, readyPkt, err := readIPC(conn)
	if err != nil {
		m.setOffline(true, true, err.Error())
		return err
	}
	if readyPkt.Evt == "ERROR" {
		msg := extractRPCError(readyPkt.Data)
		m.setOffline(true, true, msg)
		return errors.New(msg)
	}

	tok := loadToken(cfg.ClientID)
	if tok == "" {
		if err := m.sendCmd(conn, "AUTHORIZE", map[string]any{
			"client_id": cfg.ClientID,
			"scopes":    []string{"rpc", "rpc.voice.read", "rpc.voice.write"},
		}); err != nil {
			m.setOffline(true, true, err.Error())
			return err
		}
		_, authResp, err := readIPC(conn)
		if err != nil {
			m.setOffline(true, true, err.Error())
			return err
		}
		if authResp.Evt == "ERROR" {
			msg := extractRPCError(authResp.Data)
			m.setOffline(true, true, msg)
			return errors.New(msg)
		}
		var codeData struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(authResp.Data, &codeData) != nil || codeData.Code == "" {
			m.setOffline(true, true, "discord authorization cancelled")
			return errors.New("authorization cancelled")
		}
		var exp int64
		tok, exp, err = exchangeCode(ctx, cfg.ClientID, cfg.ClientSecret, codeData.Code)
		if err != nil {
			m.setOffline(true, true, err.Error())
			return err
		}
		saveToken(cfg.ClientID, tok, exp)
	}

	if err := m.sendCmd(conn, "AUTHENTICATE", map[string]any{
		"access_token": tok,
	}); err != nil {
		m.setOffline(true, true, err.Error())
		return err
	}
	_, authedPkt, err := readIPC(conn)
	if err != nil {
		m.setOffline(true, true, err.Error())
		return err
	}
	if authedPkt.Evt == "ERROR" {
		clearToken()
		msg := extractRPCError(authedPkt.Data)
		m.setOffline(true, true, msg)
		return errors.New(msg)
	}

	m.mu.Lock()
	m.conn = conn
	m.status = Status{
		Configured: true,
		Running:    true,
		Connected:  true,
	}
	m.members = make(map[string]VoiceParticipant)
	m.subChanID = ""
	m.mu.Unlock()
	m.emit()

	_ = m.subscribe(conn, "VOICE_CHANNEL_SELECT", nil)
	_ = m.subscribe(conn, "VOICE_SETTINGS_UPDATE", nil)
	_ = m.sendCmd(conn, "GET_SELECTED_VOICE_CHANNEL", nil)
	_ = m.sendCmd(conn, "GET_VOICE_SETTINGS", nil)

	for {
		op, pkt, err := readIPC(conn)
		if err != nil {
			m.setOffline(true, findIPCSocket() != "", "")
			return err
		}
		if op == opClose {
			m.setOffline(true, findIPCSocket() != "", "")
			return errors.New("ipc closed")
		}
		m.handlePacket(conn, pkt)
	}
}

func extractRPCError(data json.RawMessage) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &e) == nil && e.Message != "" {
		return e.Message
	}
	return "discord rpc error"
}

type rpcVoiceState struct {
	Nick       string `json:"nick"`
	VoiceState struct {
		Mute     bool `json:"mute"`
		Deaf     bool `json:"deaf"`
		SelfMute bool `json:"self_mute"`
		SelfDeaf bool `json:"self_deaf"`
	} `json:"voice_state"`
	User struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Avatar   string `json:"avatar"`
	} `json:"user"`
}

func participantFromRPC(vs rpcVoiceState) VoiceParticipant {
	nick := strings.TrimSpace(vs.Nick)
	if nick == "" {
		nick = vs.User.Username
	}
	avatar := ""
	if vs.User.ID != "" && vs.User.Avatar != "" {
		avatar = fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png?size=64", vs.User.ID, vs.User.Avatar)
	}
	return VoiceParticipant{
		ID:       vs.User.ID,
		Username: vs.User.Username,
		Nick:     nick,
		Avatar:   avatar,
		Mute:     vs.VoiceState.Mute || vs.VoiceState.SelfMute,
		Deaf:     vs.VoiceState.Deaf || vs.VoiceState.SelfDeaf,
	}
}

func (m *Manager) handlePacket(conn net.Conn, pkt rpcPacket) {
	switch pkt.Cmd {
	case "GET_SELECTED_VOICE_CHANNEL":
		var ch struct {
			ID          string          `json:"id"`
			Name        string          `json:"name"`
			VoiceStates []rpcVoiceState `json:"voice_states"`
		}
		if len(pkt.Data) == 0 || string(pkt.Data) == "null" {
			m.updateChannel(conn, "", "", nil)
			return
		}
		if json.Unmarshal(pkt.Data, &ch) == nil {
			m.updateChannel(conn, ch.ID, ch.Name, ch.VoiceStates)
		}
	case "GET_VOICE_SETTINGS", "SET_VOICE_SETTINGS":
		var vs struct {
			Mute bool `json:"mute"`
			Deaf bool `json:"deaf"`
		}
		if json.Unmarshal(pkt.Data, &vs) == nil {
			m.mu.Lock()
			m.status.SelfMute = vs.Mute
			m.status.SelfDeaf = vs.Deaf
			m.mu.Unlock()
			m.emit()
		}
	}

	switch pkt.Evt {
	case "VOICE_CHANNEL_SELECT":
		var ev struct {
			ChannelID string `json:"channel_id"`
		}
		if json.Unmarshal(pkt.Data, &ev) == nil {
			if ev.ChannelID == "" {
				m.updateChannel(conn, "", "", nil)
			} else {
				_ = m.sendCmd(conn, "GET_SELECTED_VOICE_CHANNEL", nil)
			}
		}
	case "VOICE_SETTINGS_UPDATE":
		var vs struct {
			Mute bool `json:"mute"`
			Deaf bool `json:"deaf"`
		}
		if json.Unmarshal(pkt.Data, &vs) == nil {
			m.mu.Lock()
			m.status.SelfMute = vs.Mute
			m.status.SelfDeaf = vs.Deaf
			m.mu.Unlock()
			m.emit()
		}
	case "VOICE_STATE_CREATE", "VOICE_STATE_UPDATE":
		var vs rpcVoiceState
		if json.Unmarshal(pkt.Data, &vs) == nil && vs.User.ID != "" {
			p := participantFromRPC(vs)
			m.mu.Lock()
			if old, ok := m.members[p.ID]; ok {
				p.Speaking = old.Speaking
			}
			m.members[p.ID] = p
			m.mu.Unlock()
			m.emit()
		}
	case "VOICE_STATE_DELETE":
		var vs rpcVoiceState
		if json.Unmarshal(pkt.Data, &vs) == nil && vs.User.ID != "" {
			m.mu.Lock()
			delete(m.members, vs.User.ID)
			m.mu.Unlock()
			m.emit()
		}
	case "SPEAKING_START":
		var sp struct {
			UserID string `json:"user_id"`
		}
		if json.Unmarshal(pkt.Data, &sp) == nil && sp.UserID != "" {
			m.mu.Lock()
			if p, ok := m.members[sp.UserID]; ok {
				p.Speaking = true
				m.members[sp.UserID] = p
			}
			m.mu.Unlock()
			m.emit()
		}
	case "SPEAKING_STOP":
		var sp struct {
			UserID string `json:"user_id"`
		}
		if json.Unmarshal(pkt.Data, &sp) == nil && sp.UserID != "" {
			m.mu.Lock()
			if p, ok := m.members[sp.UserID]; ok {
				p.Speaking = false
				m.members[sp.UserID] = p
			}
			m.mu.Unlock()
			m.emit()
		}
	}
}

func (m *Manager) updateChannel(conn net.Conn, chID, chName string, states []rpcVoiceState) {
	m.mu.Lock()
	oldChan := m.subChanID
	m.status.ChannelID = chID
	m.status.ChannelName = chName
	m.members = make(map[string]VoiceParticipant)
	for _, vs := range states {
		if vs.User.ID != "" {
			m.members[vs.User.ID] = participantFromRPC(vs)
		}
	}
	m.subChanID = chID
	m.mu.Unlock()

	if oldChan != "" && oldChan != chID {
		args := map[string]string{"channel_id": oldChan}
		_ = m.unsubscribe(conn, "VOICE_STATE_CREATE", args)
		_ = m.unsubscribe(conn, "VOICE_STATE_UPDATE", args)
		_ = m.unsubscribe(conn, "VOICE_STATE_DELETE", args)
		_ = m.unsubscribe(conn, "SPEAKING_START", args)
		_ = m.unsubscribe(conn, "SPEAKING_STOP", args)
	}
	if chID != "" && chID != oldChan {
		args := map[string]string{"channel_id": chID}
		_ = m.subscribe(conn, "VOICE_STATE_CREATE", args)
		_ = m.subscribe(conn, "VOICE_STATE_UPDATE", args)
		_ = m.subscribe(conn, "VOICE_STATE_DELETE", args)
		_ = m.subscribe(conn, "SPEAKING_START", args)
		_ = m.subscribe(conn, "SPEAKING_STOP", args)
	}
	m.emit()
}
