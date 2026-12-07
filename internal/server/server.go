package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/avw/omawebdeck/internal/config"
	"github.com/avw/omawebdeck/internal/discord"
	"github.com/avw/omawebdeck/internal/obs"
	"github.com/avw/omawebdeck/internal/system"
	"github.com/avw/omawebdeck/internal/theme"
	"github.com/avw/omawebdeck/internal/tlsutil"
	"github.com/avw/omawebdeck/internal/webcam"
	"github.com/avw/omawebdeck/web"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	qrcode "github.com/skip2/go-qrcode"
)

type volRequest struct {
	Node  string
	Value int
}

type Server struct {
	cfgStore  *config.Store
	tlsBundle *tlsutil.Bundle
	themes    *theme.Manager
	collector *system.Collector
	webcam    *webcam.Manager
	obs       *obs.Manager
	discord   *discord.Manager
	camHub    *camHub

	upgrader websocket.Upgrader

	volCh chan volRequest

	mu      sync.Mutex
	clients map[*wsClient]struct{}
}

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

type wsEnvelope struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type wsCommand struct {
	Type     string `json:"type"`
	ButtonID string `json:"button_id,omitempty"`
	Node     string `json:"node,omitempty"`
	Value    int    `json:"value,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Arg      string `json:"arg,omitempty"`
	Charging bool   `json:"charging,omitempty"`
	OLED     *bool  `json:"oled_black,omitempty"`
}

func New(cfgStore *config.Store, bundle *tlsutil.Bundle, themes *theme.Manager, cam *webcam.Manager) *Server {
	s := &Server{
		cfgStore:  cfgStore,
		tlsBundle: bundle,
		themes:    themes,
		collector: system.NewCollector(),
		webcam:    cam,
		obs:       obs.NewManager(),
		discord:   discord.NewManager(cfgStore),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		volCh:   make(chan volRequest, 1),
		clients: make(map[*wsClient]struct{}),
	}

	themes.OnChange(func(pal theme.Palette) {
		s.Broadcast("theme", pal)
	})
	cam.OnChange(func(st webcam.Status) {
		s.Broadcast("webcam", st)
	})
	s.discord.OnChange(func(st discord.Status) {
		s.Broadcast("discord", st)
	})
	s.camHub = newCamHub(func(senderLive bool, receivers int) {
		s.Broadcast("cam_p2p", map[string]any{
			"live":      senderLive,
			"receivers": receivers,
		})
	})
	return s
}

func (s *Server) PrimaryIP() string {
	if len(s.tlsBundle.LocalIPs) > 0 {
		return s.tlsBundle.LocalIPs[0]
	}
	return "127.0.0.1"
}

func (s *Server) HTTPSURL() string {
	cfg := s.cfgStore.Get().Server
	return fmt.Sprintf("https://%s:%d", s.PrimaryIP(), cfg.HTTPSPort)
}

func (s *Server) HTTPHelperURL() string {
	cfg := s.cfgStore.Get().Server
	return fmt.Sprintf("http://%s:%d", s.PrimaryIP(), cfg.HTTPHelperPort)
}

func (s *Server) Run(ctx context.Context) error {
	cfg := s.cfgStore.Get().Server

	// Start background telemetry broadcaster + non-blocking volume worker
	go s.telemetryLoop(ctx)
	go s.volumeLoop(ctx)
	go s.discord.Run(ctx)

	// Start plain HTTP server (serves full deck + CA helper at /ca-setup so iPhones work instantly without TLS friction)
	if cfg.HTTPHelperPort > 0 {
		helperSrv := &http.Server{
			Addr:    fmt.Sprintf("%s:%d", cfg.Host, cfg.HTTPHelperPort),
			Handler: s.appMux(),
		}
		go func() {
			<-ctx.Done()
			shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = helperSrv.Shutdown(shCtx)
		}()
		go func() {
			log.Printf("[http] listening on %s (full deck + iOS CA setup at /ca-setup)", helperSrv.Addr)
			if err := helperSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("[http] error: %v", err)
			}
		}()
	}

	httpsSrv := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", cfg.Host, cfg.HTTPSPort),
		Handler: s.appMux(),
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{s.tlsBundle.TLSCert},
		},
	}

	go func() {
		<-ctx.Done()
		s.webcam.Stop()
		shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpsSrv.Shutdown(shCtx)
	}()

	log.Printf("[https] listening on %s", httpsSrv.Addr)
	err := httpsSrv.ListenAndServeTLS("", "")
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func (s *Server) appMux() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(web.Assets, ".")

	mux.HandleFunc("/ca.crt", s.handleCA)
	mux.HandleFunc("/ca-setup", s.handleCASetup)
	mux.HandleFunc("/api/ws", s.handleWS)
	mux.HandleFunc("/api/cam-ws", s.handleCamWS)
	mux.HandleFunc("/api/info", s.handleInfo)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/config/reload", s.handleConfigReload)
	mux.HandleFunc("/api/theme/reload", s.handleThemeReload)
	mux.HandleFunc("/api/webrtc/offer", s.handleWebRTCOffer)
	mux.HandleFunc("/api/webrtc/stop", s.handleWebRTCStop)
	mux.HandleFunc("/api/obs/status", s.handleOBSStatus)
	mux.HandleFunc("/api/phone/battery", s.handlePhoneBattery)
	mux.HandleFunc("/api/qr", s.handleQR)

	mux.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) {
		data, err := web.Assets.ReadFile("setup.html")
		if err != nil {
			http.Error(w, "missing setup.html", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/cam-receiver", func(w http.ResponseWriter, r *http.Request) {
		data, err := web.Assets.ReadFile("cam-receiver.html")
		if err != nil {
			http.Error(w, "missing cam-receiver.html", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})

	fileServer := http.FileServer(http.FS(staticFS))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			data, err := web.Assets.ReadFile("index.html")
			if err == nil {
				html := string(data)
				if hp := s.cfgStore.Get().Server.HTTPHelperPort; hp > 0 && r.Host != "" {
					hostOnly := r.Host
					if idx := strings.LastIndex(hostOnly, ":"); idx > 0 {
						hostOnly = hostOnly[:idx]
					}
					httpIcon := fmt.Sprintf("http://%s:%d/apple-touch-icon.png?v=4", hostOnly, hp)
					html = strings.ReplaceAll(html, `href="/apple-touch-icon.png?v=4"`, `href="`+httpIcon+`"`)
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
				_, _ = w.Write([]byte(html))
				return
			}
		}
		if strings.HasSuffix(r.URL.Path, ".png") || strings.HasSuffix(r.URL.Path, ".svg") || strings.HasSuffix(r.URL.Path, ".mp4") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		} else {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		}
		fileServer.ServeHTTP(w, r)
	}))
	return mux
}

func (s *Server) handleCASetup(w http.ResponseWriter, r *http.Request) {
	httpsURL := s.HTTPSURL()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>OmaWebDeck — iOS CA Setup</title>
<style>
  body { margin:0; padding:24px; background:#0d0e12; color:#e2e4ec; font-family:ui-monospace,SFMono-Regular,Menlo,monospace; line-height:1.5; }
  .card { max-width:460px; margin:24px auto; border:1px solid #363646; background:#15161e; padding:20px; }
  h1 { margin:0 0 8px; font-size:18px; letter-spacing:.08em; color:#7aa2f7; }
  p, li { font-size:13px; color:#b8bdd0; }
  ol { padding-left:20px; }
  a.btn { display:block; text-align:center; padding:14px 16px; margin:14px 0; text-decoration:none; font-weight:700; letter-spacing:.06em; border:1px solid #7aa2f7; color:#0d0e12; background:#7aa2f7; }
  a.btn.secondary { background:transparent; color:#7aa2f7; }
</style>
</head>
<body>
<div class="card">
  <h1>OMAWEBDECK // iOS HTTPS SETUP</h1>
  <p>Safari requires trusted HTTPS to unlock the iPhone Webcam and full-screen PWA mode.</p>
  <a class="btn" href="/ca.crt">1. INSTALL LOCAL CA CERTIFICATE</a>
  <ol>
    <li>Tap <b>Allow</b> when iOS asks to download the profile.</li>
    <li>Open <b>Settings → Profile Downloaded → Install</b>.</li>
    <li>Open <b>Settings → General → About → Certificate Trust Settings</b> and enable <b>OmaWebDeck Local CA</b>.</li>
    <li>Tap below to open HTTPS, then <b>Share → Add to Home Screen</b>.</li>
  </ol>
  <a class="btn secondary" href="%s">2. OPEN OMAWEBDECK (HTTPS)</a>
  <a class="btn secondary" href="/">BACK TO HTTP DASHBOARD</a>
</div>
</body>
</html>`, httpsURL)
}

func (s *Server) handleCA(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(s.tlsBundle.CACertPath)
	if err != nil {
		http.Error(w, "CA certificate not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="omawebdeck-ca.crt"`)
	_, _ = w.Write(data)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"https_url":        s.HTTPSURL(),
		"http_helper_url":  s.HTTPHelperURL(),
		"local_ips":        s.tlsBundle.LocalIPs,
		"config_path":      s.cfgStore.Path(),
		"omarchy_detected": s.themes.OmarchyDetected(),
		"theme":            s.themes.Current(),
		"desktop_theme":    s.themes.DesktopPalette(),
		"presets":          theme.PresetNames(),
		"webcam":           s.webcam.Status(),
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.cfgStore.Get())
	case http.MethodPut, http.MethodPost:
		var next config.Config
		if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
			http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.cfgStore.Save(next); err != nil {
			http.Error(w, "save failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		s.themes.Refresh()
		s.Broadcast("config", s.cfgStore.Get())
		s.Broadcast("theme", s.themes.Current())
		writeJSON(w, map[string]any{"ok": true, "config": s.cfgStore.Get()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleConfigReload(w http.ResponseWriter, r *http.Request) {
	if err := s.cfgStore.Reload(); err != nil {
		http.Error(w, "reload failed: "+err.Error(), http.StatusBadRequest)
		return
	}
	s.themes.Refresh()
	s.Broadcast("config", s.cfgStore.Get())
	s.Broadcast("theme", s.themes.Current())
	writeJSON(w, map[string]any{
		"ok":     true,
		"config": s.cfgStore.Get(),
		"theme":  s.themes.Current(),
	})
}

func (s *Server) handleThemeReload(w http.ResponseWriter, r *http.Request) {
	changed := s.themes.Refresh()
	writeJSON(w, map[string]any{
		"ok":      true,
		"changed": changed,
		"theme":   s.themes.Current(),
	})
}

func (s *Server) handleWebRTCOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Type    webrtc.SDPType `json:"type"`
		SDP     string         `json:"sdp"`
		MirrorH bool           `json:"mirror_h"`
		FlipV   bool           `json:"flip_v"`
		Rotate  int            `json:"rotate"`
		Width   int            `json:"width"`
		Height  int            `json:"height"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid offer: "+err.Error(), http.StatusBadRequest)
		return
	}
	offer := webrtc.SessionDescription{Type: req.Type, SDP: req.SDP}
	tr := webcam.Transform{
		MirrorH: req.MirrorH,
		FlipV:   req.FlipV,
		Rotate:  req.Rotate,
		Width:   req.Width,
		Height:  req.Height,
	}
	answer, err := s.webcam.HandleOffer(offer, tr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, answer)
}

func (s *Server) handleWebRTCStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.webcam.Stop()
	writeJSON(w, map[string]any{"ok": true, "webcam": s.webcam.Status()})
}

func (s *Server) handleOBSStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.obs.Status())
}

func (s *Server) handlePhoneBattery(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if pctStr := r.URL.Query().Get("pct"); pctStr != "" {
			var pct int
			if _, err := fmt.Sscanf(pctStr, "%d", &pct); err == nil {
				chg := strings.EqualFold(r.URL.Query().Get("charging"), "1") ||
					strings.EqualFold(r.URL.Query().Get("charging"), "true")
				system.SetPhoneBattery(pct, chg, "shortcut")
				s.Broadcast("phone_battery", system.ReadPhoneBattery())
			}
		}
		writeJSON(w, system.ReadPhoneBattery())
		return
	}
	var req struct {
		Percent  int  `json:"pct"`
		Charging bool `json:"charging"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
		system.SetPhoneBattery(req.Percent, req.Charging, "shortcut")
		s.Broadcast("phone_battery", system.ReadPhoneBattery())
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	http.Error(w, "invalid payload", http.StatusBadRequest)
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	target := s.HTTPSURL()
	if r.URL.Query().Get("target") == "http" {
		target = s.HTTPHelperURL()
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 256)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &wsClient{
		conn: conn,
		send: make(chan []byte, 32),
	}

	s.mu.Lock()
	s.clients[client] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.clients, client)
		s.mu.Unlock()
		close(client.send)
		_ = conn.Close()
	}()

	// Writer goroutine
	go func() {
		for msg := range client.send {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	p2pLive, p2pRx := s.camHub.status()
	// Initial state snapshot
	s.sendTo(client, "init", map[string]any{
		"config":           s.cfgStore.Get(),
		"theme":            s.themes.Current(),
		"presets":          theme.PresetNames(),
		"omarchy_detected": s.themes.OmarchyDetected(),
		"telemetry":        s.collector.Collect(),
		"webcam":           s.webcam.Status(),
		"obs":              s.obs.Status(),
		"discord":          s.discord.Status(),
		"cam_p2p":          map[string]any{"live": p2pLive, "receivers": p2pRx},
	})

	// Reader loop
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var cmd wsCommand
		if err := json.Unmarshal(raw, &cmd); err != nil {
			continue
		}
		s.handleWSCommand(client, cmd)
	}
}

func (s *Server) handleWSCommand(client *wsClient, cmd wsCommand) {
	switch cmd.Type {
	case "action":
		btn, ok := s.cfgStore.FindButton(cmd.ButtonID)
		if !ok {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown button: " + cmd.ButtonID})
			return
		}
		if err := system.ExecuteButton(s.cfgStore.Get(), btn); err != nil {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": err.Error()})
			return
		}
		s.sendTo(client, "toast", map[string]any{"ok": true, "message": btn.Label})
		// Immediately refresh telemetry so workspace/mute state updates snappily
		go func() {
			time.Sleep(120 * time.Millisecond)
			s.Broadcast("telemetry", s.collector.Collect())
		}()

	case "workspace":
		if err := system.FocusGlobalWorkspace(cmd.Value, cmd.Arg); err != nil {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": err.Error()})
			return
		}
		go func() {
			time.Sleep(100 * time.Millisecond)
			s.Broadcast("telemetry", s.collector.Collect())
		}()

	case "volume":
		node := "@DEFAULT_AUDIO_SINK@"
		if strings.EqualFold(cmd.Node, "mic") {
			node = "@DEFAULT_AUDIO_SOURCE@"
		}
		// Coalesce latest-wins so dragging the vertical fader never queues up
		select {
		case s.volCh <- volRequest{Node: node, Value: cmd.Value}:
		default:
			select {
			case <-s.volCh:
			default:
			}
			select {
			case s.volCh <- volRequest{Node: node, Value: cmd.Value}:
			default:
			}
		}

	case "toggle_mute":
		node := "@DEFAULT_AUDIO_SINK@"
		if strings.EqualFold(cmd.Node, "mic") {
			node = "@DEFAULT_AUDIO_SOURCE@"
		}
		go func() {
			_ = system.ToggleMute(node)
			s.Broadcast("audio", system.ReadAudioState())
		}()

	case "media":
		go func() {
			_ = system.ControlMedia(cmd.Mode)
			time.Sleep(80 * time.Millisecond)
			s.Broadcast("media", system.ReadMediaState())
		}()

	case "obs":
		go func() {
			if err := s.obs.Action(cmd.Mode, cmd.Arg); err != nil {
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": err.Error()})
			}
			time.Sleep(250 * time.Millisecond)
			s.Broadcast("obs", s.obs.Status())
		}()

	case "discord":
		go func() {
			var err error
			switch cmd.Mode {
			case "toggle-mute":
				err = s.discord.ToggleMute()
			case "toggle-deaf":
				err = s.discord.ToggleDeaf()
			}
			if err != nil {
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": err.Error()})
			}
		}()

	case "screensaver":
		go func() {
			active, err := system.SetScreensaver(cmd.Mode)
			if err != nil {
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": err.Error()})
				return
			}
			s.Broadcast("screensaver", map[string]any{"active": active})
		}()

	case "phone_battery":
		system.SetPhoneBattery(cmd.Value, cmd.Charging, "browser")
		s.Broadcast("phone_battery", system.ReadPhoneBattery())

	case "set_theme":
		cfg := s.cfgStore.Get()
		if cmd.Mode != "" {
			cfg.Theme.Mode = cmd.Mode
		}
		if cmd.OLED != nil {
			cfg.Theme.OLEDBlack = *cmd.OLED
		}
		if err := s.cfgStore.Save(cfg); err == nil {
			s.themes.Refresh()
			s.Broadcast("config", s.cfgStore.Get())
			s.Broadcast("theme", s.themes.Current())
		}
	}
}

func (s *Server) volumeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-s.volCh:
			_ = system.SetVolume(req.Node, req.Value)
			// Only read lightweight audio state if no newer drag value is already queued
			if len(s.volCh) == 0 {
				s.Broadcast("audio", system.ReadAudioState())
			}
		}
	}
}

func (s *Server) telemetryLoop(ctx context.Context) {
	interval := time.Duration(s.cfgStore.Get().Server.TelemetryMs) * time.Millisecond
	if interval < 500*time.Millisecond {
		interval = 1500 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var lastOBS string
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.clientCount() == 0 {
				continue
			}
			var (
				tel any
				obs any
				wg  sync.WaitGroup
			)
			wg.Add(2)
			go func() { defer wg.Done(); tel = s.collector.Collect() }()
			go func() { defer wg.Done(); obs = s.obs.Status() }()
			wg.Wait()

			s.Broadcast("telemetry", tel)
			if rawOBS, err := json.Marshal(obs); err == nil {
				sig := string(rawOBS)
				if sig != lastOBS {
					lastOBS = sig
					s.Broadcast("obs", obs)
				}
			}
		}
	}
}

func (s *Server) clientCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients)
}

func (s *Server) sendTo(c *wsClient, typ string, data any) {
	payload, err := json.Marshal(wsEnvelope{Type: typ, Data: data})
	if err != nil {
		return
	}
	select {
	case c.send <- payload:
	default:
	}
}

func (s *Server) Broadcast(typ string, data any) {
	payload, err := json.Marshal(wsEnvelope{Type: typ, Data: data})
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		select {
		case c.send <- payload:
		default:
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
