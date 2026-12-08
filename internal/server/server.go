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
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/avw/omawebdeck/internal/audit"
	"github.com/avw/omawebdeck/internal/auth"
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

const maxWSClients = 8

type contextKey string

const ctxDeviceKey contextKey = "owd_device"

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
	auth      *auth.Store
	audit     *audit.Logger
	rl        *rateLimiter

	upgrader websocket.Upgrader

	volCh chan volRequest

	mu      sync.Mutex
	clients map[*wsClient]struct{}
}

type wsClient struct {
	conn     *websocket.Conn
	send     chan []byte
	deviceID string
	remoteIP string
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

func New(cfgStore *config.Store, bundle *tlsutil.Bundle, themes *theme.Manager, cam *webcam.Manager, authStore *auth.Store, auditLog *audit.Logger) *Server {
	s := &Server{
		cfgStore:  cfgStore,
		tlsBundle: bundle,
		themes:    themes,
		collector: system.NewCollector(),
		webcam:    cam,
		obs:       obs.NewManager(),
		discord:   discord.NewManager(cfgStore),
		auth:      authStore,
		audit:     auditLog,
		rl:        newRateLimiter(),
		upgrader: websocket.Upgrader{
			Subprotocols: []string{"omawebdeck.v1"},
			CheckOrigin: func(r *http.Request) bool {
				return isAllowedOrigin(r.Header.Get("Origin"), r, bundle.LocalIPs)
			},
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

	go s.telemetryLoop(ctx)
	go s.volumeLoop(ctx)
	go s.discord.Run(ctx)
	startMDNS(ctx)

	// HTTP helper serves ONLY the CA setup & pairing page; all other routes redirect 301 to HTTPS.
	if cfg.HTTPHelperPort > 0 {
		helperSrv := &http.Server{
			Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.HTTPHelperPort),
			Handler:      securityHeaders(s.httpHelperMux()),
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  120 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = helperSrv.Shutdown(shCtx)
		}()
		go func() {
			log.Printf("[http] listening on %s (CA setup helper only; deck redirects to HTTPS)", helperSrv.Addr)
			if err := helperSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("[http] error: %v", err)
			}
		}()
	}

	httpsSrv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.HTTPSPort),
		Handler:      securityHeaders(s.appMux()),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  120 * time.Second,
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

// httpHelperMux serves only the CA onboarding flow and redirects everything else to HTTPS.
func (s *Server) httpHelperMux() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(web.Assets, ".")
	fileServer := http.FileServer(http.FS(staticFS))

	mux.HandleFunc("/ca.crt", s.handleCA)
	mux.HandleFunc("/ca-setup", s.handleCASetup)
	mux.HandleFunc("/setup", s.handleSetupHTML)
	mux.HandleFunc("/setup.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})
	mux.HandleFunc("/styles.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})
	mux.HandleFunc("/icon.svg", fileServer.ServeHTTP)
	mux.HandleFunc("/apple-touch-icon.png", fileServer.ServeHTTP)
	mux.HandleFunc("/api/pair", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusForbidden, "pairing requires HTTPS")
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpsPort := s.cfgStore.Get().Server.HTTPSPort
		hostOnly := stripPort(r.Host)
		if hostOnly == "" {
			hostOnly = s.PrimaryIP()
		}
		target := fmt.Sprintf("https://%s:%d%s", hostOnly, httpsPort, r.URL.RequestURI())
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})
	return mux
}

func (s *Server) appMux() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(web.Assets, ".")
	fileServer := http.FileServer(http.FS(staticFS))

	// Public onboarding & pairing routes
	mux.HandleFunc("/ca.crt", s.handleCA)
	mux.HandleFunc("/ca-setup", s.handleCASetup)
	mux.HandleFunc("/setup", s.handleSetupHTML)
	mux.HandleFunc("/api/pair", s.handlePair)
	mux.HandleFunc("/api/pair/request", s.handlePairRequest)
	mux.HandleFunc("/api/pair/status", s.handlePairStatus)

	// Authenticated routes
	mux.Handle("/api/pair/pending", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handlePairPending))))
	mux.Handle("/api/pair/approve", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handlePairApprove))))
	mux.Handle("/api/ws", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleWS))))
	mux.Handle("/api/cam-ws", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleCamWS))))
	mux.Handle("/api/info", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleInfo))))
	mux.Handle("/api/config", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleConfig))))
	mux.Handle("/api/config/reload", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleConfigReload))))
	mux.Handle("/api/config/restore", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleConfigRestore))))
	mux.Handle("/api/config/test-button", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleTestButton))))
	mux.Handle("/api/theme/reload", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleThemeReload))))
	mux.Handle("/api/webrtc/offer", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleWebRTCOffer))))
	mux.Handle("/api/webrtc/stop", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleWebRTCStop))))
	mux.Handle("/api/obs/status", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleOBSStatus))))
	mux.Handle("/api/phone/battery", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handlePhoneBattery))))
	mux.Handle("/api/qr", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleQR))))
	mux.Handle("/api/devices", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleDevices))))
	mux.Handle("/api/devices/revoke", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleDevicesRevoke))))
	mux.Handle("/api/media/art", s.withRateLimit(s.withAuth(http.HandlerFunc(s.handleMediaArt))))

	mux.Handle("/cam-receiver", s.withAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := web.Assets.ReadFile("cam-receiver.html")
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})))

	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			data, err := web.Assets.ReadFile("index.html")
			if err == nil {
				html := string(data)
				if hp := s.cfgStore.Get().Server.HTTPHelperPort; hp > 0 && r.Host != "" {
					hostOnly := stripPort(r.Host)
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

func (s *Server) handleSetupHTML(w http.ResponseWriter, r *http.Request) {
	data, err := web.Assets.ReadFile("setup.html")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) withRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := extractIP(r.RemoteAddr)
		if ok, retry := s.rl.allowAPI(ip); !ok {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
			writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := extractIP(r.RemoteAddr)

		// Anti-CSRF: validate Origin/Referer on state-changing requests
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete || r.Method == http.MethodPatch {
			origin := r.Header.Get("Origin")
			if origin == "" {
				origin = r.Header.Get("Referer")
			}
			if origin != "" && !isAllowedOrigin(origin, r, s.tlsBundle.LocalIPs) {
				s.audit.Log("-", ip, "csrf_reject", r.URL.Path, false)
				writeJSONError(w, http.StatusForbidden, "forbidden origin")
				return
			}
		}

		tok := extractBearerToken(r)
		if tok == "" && isLoopbackIP(ip) {
			dev := auth.PublicDevice{ID: "desktop-local", Name: "Desktop Local"}
			ctx := context.WithValue(r.Context(), ctxDeviceKey, dev)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if s.auth == nil || !s.auth.HasDevices() {
			if tok != "" && s.auth != nil {
				if dev, ok, _ := s.auth.Authenticate(tok, ip); ok {
					ctx := context.WithValue(r.Context(), ctxDeviceKey, dev)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
			writeJSONError(w, http.StatusUnauthorized, "pairing required: open /setup on desktop or pair via POST /api/pair")
			return
		}

		dev, ok, reason := s.auth.Authenticate(tok, ip)
		if !ok {
			s.audit.Log("-", ip, "auth_fail", reason, false)
			writeJSONError(w, http.StatusUnauthorized, reason)
			return
		}
		ctx := context.WithValue(r.Context(), ctxDeviceKey, dev)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func extractBearerToken(r *http.Request) string {
	ah := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(ah) > 7 && strings.EqualFold(ah[:7], "Bearer ") {
		return strings.TrimSpace(ah[7:])
	}
	// WebSocket browser clients pass token via Sec-WebSocket-Protocol: omawebdeck.v1, bearer.<token>
	for _, proto := range websocket.Subprotocols(r) {
		if strings.HasPrefix(proto, "bearer.") {
			return strings.TrimPrefix(proto, "bearer.")
		}
	}
	return ""
}

func deviceFromCtx(r *http.Request) auth.PublicDevice {
	if dev, ok := r.Context().Value(ctxDeviceKey).(auth.PublicDevice); ok {
		return dev
	}
	return auth.PublicDevice{ID: "-"}
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Reject plain HTTP pairing attempts even if routed here
	if r.TLS == nil && !isLoopbackIP(extractIP(r.RemoteAddr)) {
		writeJSONError(w, http.StatusForbidden, "pairing requires HTTPS")
		return
	}

	ip := extractIP(r.RemoteAddr)
	if ok, retry := s.rl.allowPair(ip); !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
		s.audit.Log("-", ip, "pair_ratelimit", "blocked", false)
		writeJSONError(w, http.StatusTooManyRequests, "too many pairing attempts")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		Token      string `json:"token"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}

	dev, plainToken, err := s.auth.Pair(req.Token, req.DeviceName, ip)
	if err != nil {
		s.rl.recordPairResult(ip, false)
		s.audit.Log("-", ip, "pair", req.DeviceName, false)
		writeJSONError(w, http.StatusUnauthorized, "invalid pairing token or recovery code")
		return
	}
	s.rl.recordPairResult(ip, true)
	s.audit.Log(dev.ID, ip, "pair", dev.Name, true)

	writeJSON(w, map[string]any{
		"ok":     true,
		"device": dev,
		"token":  plainToken,
	})
}

func (s *Server) handlePairRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ip := extractIP(r.RemoteAddr)
	if r.TLS == nil && !isLoopbackIP(ip) {
		writeJSONError(w, http.StatusForbidden, "pairing requires HTTPS")
		return
	}
	if ok, retry := s.rl.allowPair(ip); !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
		writeJSONError(w, http.StatusTooManyRequests, "too many pairing attempts")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req struct {
		DeviceName string `json:"device_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	pr, err := s.auth.CreatePairRequest(req.DeviceName, ip)
	if err != nil {
		writeJSONError(w, http.StatusTooManyRequests, "too many pending pairing requests")
		return
	}
	s.audit.Log("-", ip, "pair_request", pr.DeviceName, true)

	// Notify desktop user via notify-send (best-effort)
	go func(name, code, srcIP string) {
		if _, err := exec.LookPath("notify-send"); err == nil {
			formatted := code[:3] + " " + code[3:]
			_ = exec.Command("notify-send", "-a", "OmaWebDeck",
				"Device Pairing Request",
				fmt.Sprintf("%s (%s) — Code: %s\nApprove in the OmaWebDeck bar plugin.", name, srcIP, formatted),
			).Run()
		}
	}(pr.DeviceName, pr.Code, ip)

	writeJSON(w, map[string]any{
		"id":         pr.ID,
		"code":       pr.Code,
		"expires_in": 120,
	})
}

func (s *Server) handlePairStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "missing id")
		return
	}
	status, dev, tok := s.auth.ClaimPairRequest(id)
	resp := map[string]any{"status": status}
	if status == "approved" {
		resp["device"] = dev
		resp["token"] = tok
	}
	writeJSON(w, resp)
}

func (s *Server) handlePairPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	dev := deviceFromCtx(r)
	if dev.ID != "cli" && dev.ID != "desktop-local" {
		writeJSONError(w, http.StatusForbidden, "desktop only")
		return
	}
	writeJSON(w, map[string]any{"requests": s.auth.ListPendingRequests()})
}

func (s *Server) handlePairApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cur := deviceFromCtx(r)
	ip := extractIP(r.RemoteAddr)
	if cur.ID != "cli" && cur.ID != "desktop-local" {
		writeJSONError(w, http.StatusForbidden, "desktop only")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req struct {
		ID      string `json:"id"`
		Approve bool   `json:"approve"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if !req.Approve {
		s.auth.DenyPairRequest(req.ID)
		s.audit.Log(cur.ID, ip, "pair_deny", req.ID, true)
		writeJSON(w, map[string]any{"ok": true, "status": "denied"})
		return
	}
	dev, err := s.auth.ApprovePairRequest(req.ID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "request not found or expired")
		return
	}
	s.audit.Log(cur.ID, ip, "pair_approve", dev.ID, true)
	writeJSON(w, map[string]any{"ok": true, "status": "approved", "device": dev})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cur := deviceFromCtx(r)
	writeJSON(w, map[string]any{
		"devices":        s.auth.List(),
		"current_device": cur.ID,
		"ws_clients":     s.clientCount(),
	})
}

func (s *Server) handleDevicesRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		ID  string `json:"id"`
		All bool   `json:"all"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	cur := deviceFromCtx(r)
	ip := extractIP(r.RemoteAddr)

	if req.All {
		n := s.auth.RevokeAll()
		s.disconnectAllDevices()
		s.audit.Log(cur.ID, ip, "revoke_all", fmt.Sprintf("%d", n), true)
		writeJSON(w, map[string]any{"ok": true, "revoked": n})
		return
	}
	if req.ID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing device id")
		return
	}
	if !s.auth.Revoke(req.ID) {
		writeJSONError(w, http.StatusNotFound, "device not found")
		return
	}
	s.disconnectDevice(req.ID)
	s.audit.Log(cur.ID, ip, "revoke", req.ID, true)
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) disconnectDevice(deviceID string) {
	s.mu.Lock()
	var targets []*wsClient
	for c := range s.clients {
		if c.deviceID == deviceID {
			targets = append(targets, c)
		}
	}
	s.mu.Unlock()
	for _, c := range targets {
		_ = c.conn.Close()
	}
}

func (s *Server) disconnectAllDevices() {
	s.mu.Lock()
	var targets []*wsClient
	for c := range s.clients {
		targets = append(targets, c)
	}
	s.mu.Unlock()
	for _, c := range targets {
		_ = c.conn.Close()
	}
}

func (s *Server) handleCASetup(w http.ResponseWriter, r *http.Request) {
	httpsURL := s.HTTPSURL()
	fp := s.tlsBundle.CAFingerprint
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>OmaWebDeck — iOS CA Setup</title>
<style>
  body { margin:0; padding:24px; background:#0d0e12; color:#e2e4ec; font-family:ui-monospace,SFMono-Regular,Menlo,monospace; line-height:1.5; }
  .card { max-width:480px; margin:24px auto; border:1px solid #363646; background:#15161e; padding:20px; }
  h1 { margin:0 0 8px; font-size:18px; letter-spacing:.08em; color:#7aa2f7; }
  p, li { font-size:13px; color:#b8bdd0; }
  ol { padding-left:20px; }
  code { font-size:11px; word-break:break-all; color:#9ece6a; }
  a.btn { display:block; text-align:center; padding:14px 16px; margin:14px 0; text-decoration:none; font-weight:700; letter-spacing:.06em; border:1px solid #7aa2f7; color:#0d0e12; background:#7aa2f7; }
  a.btn.secondary { background:transparent; color:#7aa2f7; }
</style>
</head>
<body>
<div class="card">
  <h1>OMAWEBDECK // iOS HTTPS SETUP</h1>
  <p>Safari requires trusted HTTPS to unlock the iPhone Webcam, secure pairing, and full-screen PWA mode.</p>
  <p>CA SHA-256 Fingerprint:<br><code>%s</code></p>
  <a class="btn" href="/ca.crt">1. INSTALL LOCAL CA CERTIFICATE</a>
  <ol>
    <li>Tap <b>Allow</b> when iOS asks to download the profile.</li>
    <li>Open <b>Settings → Profile Downloaded → Install</b>.</li>
    <li>Open <b>Settings → General → About → Certificate Trust Settings</b> and enable <b>OmaWebDeck Local CA</b>.</li>
    <li>Open HTTPS below and enter the pairing token shown in your desktop terminal.</li>
  </ol>
  <a class="btn secondary" href="%s/setup">2. OPEN PAIRING &amp; DECK (HTTPS)</a>
</div>
</body>
</html>`, fp, httpsURL)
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
	hasDevices := s.auth != nil && s.auth.HasDevices()
	writeJSON(w, map[string]any{
		"https_url":        s.HTTPSURL(),
		"http_helper_url":  s.HTTPHelperURL(),
		"local_ips":        s.tlsBundle.LocalIPs,
		"ca_fingerprint":   s.tlsBundle.CAFingerprint,
		"ca_not_after":     s.tlsBundle.CANotAfter,
		"config_path":      s.cfgStore.Path(),
		"has_backup":       s.cfgStore.HasBackup(),
		"paired_devices":   hasDevices,
		"omarchy_detected": s.themes.OmarchyDetected(),
		"theme":            s.themes.Current(),
		"desktop_theme":    s.themes.DesktopPalette(),
		"presets":          theme.PresetNames(),
		"webcam":           s.webcam.Status(),
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	dev := deviceFromCtx(r)
	ip := extractIP(r.RemoteAddr)

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.cfgStore.GetRedacted())
	case http.MethodPut, http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		var next config.Config
		if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
			log.Printf("[config] invalid JSON from %s: %v", ip, err)
			writeJSONError(w, http.StatusBadRequest, "invalid request")
			return
		}

		// A4.1: Only desktop-local / CLI can create or modify shell/hyprctl buttons via API
		if dev.ID != "cli" && dev.ID != "desktop-local" {
			if hasPrivilegedButtonChanges(s.cfgStore.Get(), next) {
				s.audit.Log(dev.ID, ip, "config_save_denied", "shell/hyprctl_change", false)
				writeJSONError(w, http.StatusForbidden, "shell and hyprctl buttons can only be modified from desktop or config.toml")
				return
			}
		}

		if err := s.cfgStore.Save(next); err != nil {
			log.Printf("[config] save error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal error")
			return
		}
		s.audit.Log(dev.ID, ip, "config_save", "config.toml", true)
		s.themes.Refresh()
		redacted := s.cfgStore.GetRedacted()
		s.Broadcast("config", redacted)
		s.Broadcast("theme", s.themes.Current())
		writeJSON(w, map[string]any{"ok": true, "config": redacted})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func hasPrivilegedButtonChanges(cur, next config.Config) bool {
	extractPriv := func(c config.Config) map[string]string {
		m := make(map[string]string)
		for _, p := range c.Pages {
			for _, b := range p.Buttons {
				k := strings.ToLower(strings.TrimSpace(b.Kind))
				if k == "shell" || k == "hyprctl" {
					m[b.ID] = k + ":" + b.Command
				}
			}
		}
		return m
	}
	oldMap := extractPriv(cur)
	newMap := extractPriv(next)
	for id, sig := range newMap {
		if oldMap[id] != sig {
			return true
		}
	}
	return false
}

func (s *Server) handleConfigReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.cfgStore.Reload(); err != nil {
		log.Printf("[config] reload error: %v", err)
		writeJSONError(w, http.StatusBadRequest, "reload failed")
		return
	}
	dev := deviceFromCtx(r)
	s.audit.Log(dev.ID, extractIP(r.RemoteAddr), "config_reload", "config.toml", true)
	s.themes.Refresh()
	redacted := s.cfgStore.GetRedacted()
	s.Broadcast("config", redacted)
	s.Broadcast("theme", s.themes.Current())
	writeJSON(w, map[string]any{
		"ok":     true,
		"config": redacted,
		"theme":  s.themes.Current(),
	})
}

func (s *Server) handleConfigRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.cfgStore.RestoreBackup(); err != nil {
		log.Printf("[config] restore error: %v", err)
		writeJSONError(w, http.StatusBadRequest, "restore failed")
		return
	}
	dev := deviceFromCtx(r)
	s.audit.Log(dev.ID, extractIP(r.RemoteAddr), "config_restore", "config.toml.bak.1", true)
	s.themes.Refresh()
	redacted := s.cfgStore.GetRedacted()
	s.Broadcast("config", redacted)
	s.Broadcast("theme", s.themes.Current())
	writeJSON(w, map[string]any{"ok": true, "config": redacted})
}

func (s *Server) handleTestButton(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		ButtonID string `json:"button_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ButtonID == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	btn, ok := s.cfgStore.FindButton(req.ButtonID)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "button not found")
		return
	}
	dev := deviceFromCtx(r)
	ip := extractIP(r.RemoteAddr)
	if err := system.ExecuteButton(s.cfgStore.Get(), btn); err != nil {
		s.audit.Log(dev.ID, ip, "test_button", btn.ID, false)
		log.Printf("[action] test button %s failed: %v", btn.ID, err)
		writeJSONError(w, http.StatusBadRequest, "action failed")
		return
	}
	s.audit.Log(dev.ID, ip, "test_button", btn.ID, true)
	writeJSON(w, map[string]any{"ok": true, "label": btn.Label})
}

func (s *Server) handleThemeReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	changed := s.themes.Refresh()
	writeJSON(w, map[string]any{
		"ok":      true,
		"changed": changed,
		"theme":   s.themes.Current(),
	})
}

func (s *Server) handleWebRTCOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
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
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if req.Type != webrtc.SDPTypeOffer || len(req.SDP) == 0 || len(req.SDP) > 64*1024 {
		writeJSONError(w, http.StatusBadRequest, "invalid offer")
		return
	}
	if req.Rotate != 0 && req.Rotate != 90 && req.Rotate != 180 && req.Rotate != 270 {
		writeJSONError(w, http.StatusBadRequest, "invalid rotate")
		return
	}
	if req.Width < 0 || req.Width > 3840 || req.Height < 0 || req.Height > 2160 {
		writeJSONError(w, http.StatusBadRequest, "invalid dimensions")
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
		log.Printf("[webcam] HandleOffer error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	dev := deviceFromCtx(r)
	s.audit.Log(dev.ID, extractIP(r.RemoteAddr), "webcam_start", fmt.Sprintf("%dx%d", req.Width, req.Height), true)
	writeJSON(w, answer)
}

func (s *Server) handleWebRTCStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.webcam.Stop()
	dev := deviceFromCtx(r)
	s.audit.Log(dev.ID, extractIP(r.RemoteAddr), "webcam_stop", "v4l2", true)
	writeJSON(w, map[string]any{"ok": true, "webcam": s.webcam.Status()})
}

func (s *Server) handleOBSStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	st := s.obs.Status()
	if st.Error != "" {
		st.Error = "obs-websocket unavailable"
	}
	writeJSON(w, st)
}

func (s *Server) handleMediaArt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		http.NotFound(w, r)
		return
	}
	data, ctype, ok := system.ReadMediaArt(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(data)
}

func (s *Server) handlePhoneBattery(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, system.ReadPhoneBattery())
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		Percent  int  `json:"pct"`
		Charging bool `json:"charging"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if req.Percent < 0 || req.Percent > 100 {
		writeJSONError(w, http.StatusBadRequest, "invalid battery percentage")
		return
	}
	system.SetPhoneBattery(req.Percent, req.Charging, "shortcut")
	s.Broadcast("phone_battery", system.ReadPhoneBattery())
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	target := s.HTTPSURL()
	if r.URL.Query().Get("target") == "http" {
		target = s.HTTPHelperURL() + "/ca-setup"
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 256)
	if err != nil {
		log.Printf("[qr] encode error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.clientCount() >= maxWSClients {
		writeJSONError(w, http.StatusTooManyRequests, "too many concurrent websocket clients")
		return
	}

	dev := deviceFromCtx(r)
	ip := extractIP(r.RemoteAddr)

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(64 << 10)

	idleHours := s.cfgStore.Get().Server.WSIdleHours
	if idleHours <= 0 {
		idleHours = 12
	}
	idleDur := time.Duration(idleHours) * time.Hour

	client := &wsClient{
		conn:     conn,
		send:     make(chan []byte, 32),
		deviceID: dev.ID,
		remoteIP: ip,
	}

	s.mu.Lock()
	s.clients[client] = struct{}{}
	count := len(s.clients)
	s.mu.Unlock()
	s.Broadcast("clients_count", map[string]any{"count": count})

	defer func() {
		s.mu.Lock()
		delete(s.clients, client)
		rem := len(s.clients)
		s.mu.Unlock()
		close(client.send)
		_ = conn.Close()
		s.Broadcast("clients_count", map[string]any{"count": rem})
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
	s.sendTo(client, "init", map[string]any{
		"config":           s.cfgStore.GetRedacted(),
		"theme":            s.themes.Current(),
		"presets":          theme.PresetNames(),
		"omarchy_detected": s.themes.OmarchyDetected(),
		"telemetry":        s.collector.Collect(),
		"webcam":           s.webcam.Status(),
		"obs":              s.obs.Status(),
		"discord":          s.discord.Status(),
		"cam_p2p":          map[string]any{"live": p2pLive, "receivers": p2pRx},
		"device":           dev,
		"clients_count":    count,
	})

	// Reader loop with inactivity auto-lock
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleDur))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			if netErr, ok := err.(interface{ Timeout() bool }); ok && netErr.Timeout() {
				s.sendTo(client, "session_expired", map[string]any{"reason": "inactivity"})
				time.Sleep(50 * time.Millisecond)
			}
			return
		}
		var cmd wsCommand
		if err := json.Unmarshal(raw, &cmd); err != nil {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Invalid command"})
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
			s.audit.Log(client.deviceID, client.remoteIP, "action", cmd.ButtonID, false)
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown button"})
			return
		}
		execBtn := btn
		if cmd.Mode == "long" && btn.LongKind != "" {
			execBtn.Kind = btn.LongKind
			execBtn.Command = btn.LongCommand
		}
		if err := system.ExecuteButton(s.cfgStore.Get(), execBtn); err != nil {
			s.audit.Log(client.deviceID, client.remoteIP, "action:"+execBtn.Kind, btn.ID, false)
			log.Printf("[action] button %s failed: %v", btn.ID, err)
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Action failed"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "action:"+execBtn.Kind, btn.ID, true)
		s.sendTo(client, "toast", map[string]any{"ok": true, "message": btn.Label})
		go func() {
			time.Sleep(120 * time.Millisecond)
			s.Broadcast("telemetry", s.collector.Collect())
		}()

	case "workspace":
		if cmd.Value < 1 || cmd.Value > 100 {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Invalid workspace"})
			return
		}
		if err := system.FocusGlobalWorkspace(cmd.Value, cmd.Arg); err != nil {
			s.audit.Log(client.deviceID, client.remoteIP, "workspace", fmt.Sprintf("%d", cmd.Value), false)
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Workspace switch failed"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "workspace", fmt.Sprintf("%d", cmd.Value), true)
		go func() {
			time.Sleep(100 * time.Millisecond)
			s.Broadcast("telemetry", s.collector.Collect())
		}()

	case "volume":
		if cmd.Value < 0 || cmd.Value > 100 {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Volume must be 0..100"})
			return
		}
		node := "@DEFAULT_AUDIO_SINK@"
		if strings.EqualFold(cmd.Node, "mic") {
			node = "@DEFAULT_AUDIO_SOURCE@"
		}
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
		s.audit.Log(client.deviceID, client.remoteIP, "toggle_mute", node, true)
		go func() {
			_ = system.ToggleMute(node)
			s.Broadcast("audio", system.ReadAudioState())
		}()

	case "media":
		switch cmd.Mode {
		case "play-pause", "next", "prev", "stop":
		default:
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown media command"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "media", cmd.Mode, true)
		go func() {
			_ = system.ControlMedia(cmd.Mode)
			time.Sleep(80 * time.Millisecond)
			s.Broadcast("media", system.ReadMediaState())
		}()

	case "obs":
		switch strings.ToLower(strings.TrimSpace(cmd.Mode)) {
		case "toggle_obs", "scene", "preview_scene", "transition", "toggle_studio",
			"toggle_virtualcam", "toggle_record", "toggle_pause_record",
			"toggle_stream", "toggle_replay", "save_replay", "toggle_input_mute":
		default:
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown OBS command"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "obs:"+cmd.Mode, cmd.Arg, true)
		go func() {
			if err := s.obs.Action(cmd.Mode, cmd.Arg); err != nil {
				log.Printf("[obs] action %s failed: %v", cmd.Mode, err)
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": "OBS action failed"})
			}
			time.Sleep(250 * time.Millisecond)
			s.Broadcast("obs", s.obs.Status())
		}()

	case "discord":
		if cmd.Mode != "toggle-mute" && cmd.Mode != "toggle-deaf" {
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown Discord command"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "discord", cmd.Mode, true)
		go func() {
			var err error
			switch cmd.Mode {
			case "toggle-mute":
				err = s.discord.ToggleMute()
			case "toggle-deaf":
				err = s.discord.ToggleDeaf()
			}
			if err != nil {
				log.Printf("[discord] action %s failed: %v", cmd.Mode, err)
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Discord action failed"})
			}
		}()

	case "screensaver":
		mode := strings.ToLower(strings.TrimSpace(cmd.Mode))
		switch mode {
		case "on":
			mode = "start"
		case "off":
			mode = "stop"
		case "start", "stop", "toggle":
		default:
			s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown screensaver mode"})
			return
		}
		s.audit.Log(client.deviceID, client.remoteIP, "screensaver", mode, true)
		go func() {
			active, err := system.SetScreensaver(mode)
			if err != nil {
				log.Printf("[screensaver] error: %v", err)
				s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Screensaver failed"})
				return
			}
			s.Broadcast("screensaver", map[string]any{"active": active})
		}()

	case "phone_battery":
		if cmd.Value < 0 || cmd.Value > 100 {
			return
		}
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
			s.audit.Log(client.deviceID, client.remoteIP, "set_theme", cfg.Theme.Mode, true)
			s.themes.Refresh()
			s.Broadcast("config", s.cfgStore.GetRedacted())
			s.Broadcast("theme", s.themes.Current())
		}

	case "ping":
		s.sendTo(client, "pong", nil)

	default:
		s.audit.Log(client.deviceID, client.remoteIP, "unknown_ws_cmd", cmd.Type, false)
		log.Printf("[ws] unknown command type %q from %s", cmd.Type, client.remoteIP)
		s.sendTo(client, "toast", map[string]any{"ok": false, "message": "Unknown command"})
	}
}

func (s *Server) volumeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-s.volCh:
			_ = system.SetVolume(req.Node, req.Value)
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

	var lastTel, lastOBS string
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

			if rawTel, err := json.Marshal(tel); err == nil {
				sig := string(rawTel)
				if sig != lastTel {
					lastTel = sig
					s.Broadcast("telemetry", tel)
				}
			}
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

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg})
}
