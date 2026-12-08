package server

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/avw/omawebdeck/internal/audit"
	"github.com/avw/omawebdeck/internal/auth"
	"github.com/avw/omawebdeck/internal/config"
	"github.com/avw/omawebdeck/internal/theme"
	"github.com/avw/omawebdeck/internal/tlsutil"
	"github.com/avw/omawebdeck/internal/webcam"
	"github.com/gorilla/websocket"
)

func newTestServer(t *testing.T) (*Server, *auth.Store, *config.Store) {
	t.Helper()
	dir := t.TempDir()
	cfgStore, err := config.LoadOrCreate(filepath.Join(dir, "config.toml"))
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	cfg := cfgStore.Get()
	cfg.Discord.Enabled = true
	cfg.Discord.ClientID = "test-cid"
	cfg.Discord.ClientSecret = "TOP-SECRET-VALUE-123"
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	bundle, err := tlsutil.Ensure(filepath.Join(dir, "certs"))
	if err != nil {
		t.Fatalf("tlsutil.Ensure: %v", err)
	}
	authStore, err := auth.NewStore(dir, 90)
	if err != nil {
		t.Fatalf("auth.NewStore: %v", err)
	}
	auditLog, err := audit.NewLogger(dir)
	if err != nil {
		t.Fatalf("audit.NewLogger: %v", err)
	}
	themes := theme.NewManager(cfgStore)
	cam := webcam.NewManager(cfgStore)
	srv := New(cfgStore, bundle, themes, cam, authStore, auditLog)
	return srv, authStore, cfgStore
}

func doTLSReq(t *testing.T, handler http.Handler, method, path, body, token, remoteAddr string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "https://192.168.1.10:8443"+path, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.TLS = &tls.ConnectionState{}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestAuthSecretRedactionAndRoutes(t *testing.T) {
	srv, authStore, _ := newTestServer(t)
	h := securityHeaders(srv.appMux())

	// 1. Unpaired non-loopback -> 401 on protected routes
	for _, path := range []string{"/api/info", "/api/config", "/api/obs/status", "/api/devices", "/cam-receiver"} {
		rr := doTLSReq(t, h, http.MethodGet, path, "", "", "192.168.1.50:12345")
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s without token expected 401, got %d", path, rr.Code)
		}
	}

	// 2. /ca.key must always 404
	rrKey := doTLSReq(t, h, http.MethodGet, "/ca.key", "", "", "192.168.1.50:12345")
	if rrKey.Code != http.StatusNotFound {
		t.Fatalf("GET /ca.key expected 404, got %d", rrKey.Code)
	}

	// 3. Pair a device
	pairBody, _ := json.Marshal(map[string]string{"token": authStore.PairingToken(), "device_name": "TestPhone"})
	rrPair := doTLSReq(t, h, http.MethodPost, "/api/pair", string(pairBody), "", "192.168.1.50:12345")
	if rrPair.Code != http.StatusOK {
		t.Fatalf("POST /api/pair expected 200, got %d: %s", rrPair.Code, rrPair.Body.String())
	}
	var pairResp struct {
		Token  string            `json:"token"`
		Device auth.PublicDevice `json:"device"`
	}
	_ = json.Unmarshal(rrPair.Body.Bytes(), &pairResp)
	if pairResp.Token == "" {
		t.Fatal("expected device token from /api/pair")
	}

	// 4. Valid token -> 200 on GET /api/config, and NEVER contains client_secret
	rrCfg := doTLSReq(t, h, http.MethodGet, "/api/config", "", pairResp.Token, "192.168.1.50:12345")
	if rrCfg.Code != http.StatusOK {
		t.Fatalf("GET /api/config expected 200, got %d", rrCfg.Code)
	}
	if strings.Contains(rrCfg.Body.String(), "TOP-SECRET-VALUE-123") {
		t.Fatal("GET /api/config leaked client_secret!")
	}

	// 5. Security headers present
	if rrCfg.Header().Get("X-Frame-Options") != "DENY" || rrCfg.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing expected security headers")
	}

	// 6. State-changing GETs must fail with 405
	for _, path := range []string{"/api/config/reload", "/api/theme/reload"} {
		rr := doTLSReq(t, h, http.MethodGet, path, "", pairResp.Token, "192.168.1.50:12345")
		if rr.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s expected 405, got %d", path, rr.Code)
		}
	}

	// 7. Non-desktop client cannot add/modify shell button via PUT /api/config
	var cfgObj config.Config
	_ = json.Unmarshal(rrCfg.Body.Bytes(), &cfgObj)
	cfgObj.Pages[0].Buttons = append(cfgObj.Pages[0].Buttons, config.Button{
		ID: "evil", Label: "EVIL", Kind: "shell", Command: "id",
	})
	modBody, _ := json.Marshal(cfgObj)
	rrPut := doTLSReq(t, h, http.MethodPut, "/api/config", string(modBody), pairResp.Token, "192.168.1.50:12345")
	if rrPut.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-desktop adds shell button, got %d", rrPut.Code)
	}

	// 8. Revoke device -> token returns 401
	authStore.Revoke(pairResp.Device.ID)
	rrAfter := doTLSReq(t, h, http.MethodGet, "/api/info", "", pairResp.Token, "192.168.1.50:12345")
	if rrAfter.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token expected 401, got %d", rrAfter.Code)
	}
}

func TestPairingRateLimitAndValidation(t *testing.T) {
	srv, authStore, _ := newTestServer(t)
	h := securityHeaders(srv.appMux())

	// Wrong pairing attempts trigger rate limit (10/hr)
	for i := 0; i < 12; i++ {
		rr := doTLSReq(t, h, http.MethodPost, "/api/pair", `{"token":"bad"}`, "", "192.168.1.99:4444")
		if i >= 10 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt %d expected 429, got %d", i, rr.Code)
		}
	}

	// Pair valid device for validation tests
	_, tok, err := authStore.Pair(authStore.PairingToken(), "ValPhone", "192.168.1.77")
	if err != nil {
		t.Fatal(err)
	}

	// Invalid rotate in WebRTC offer
	rrRot := doTLSReq(t, h, http.MethodPost, "/api/webrtc/offer", `{"type":"offer","sdp":"v=0","rotate":45}`, tok, "192.168.1.77:1234")
	if rrRot.Code != http.StatusBadRequest {
		t.Fatalf("invalid rotate expected 400, got %d", rrRot.Code)
	}

	// Oversized body (>256 KiB) in PUT /api/config
	huge := `{"server":{"host":"` + strings.Repeat("a", 300*1024) + `"}}`
	rrHuge := doTLSReq(t, h, http.MethodPut, "/api/config", huge, tok, "192.168.1.77:1234")
	if rrHuge.Code != http.StatusBadRequest {
		t.Fatalf("oversized config body expected 400, got %d", rrHuge.Code)
	}
}

func TestHTTPHelperRedirectsToHTTPS(t *testing.T) {
	srv, _, _ := newTestServer(t)
	h := securityHeaders(srv.httpHelperMux())

	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:8442/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301 redirect on HTTP helper /, got %d", rr.Code)
	}
	if !strings.HasPrefix(rr.Header().Get("Location"), "https://") {
		t.Fatalf("expected https redirect, got %q", rr.Header().Get("Location"))
	}
}

func TestWebSocketOriginAuthAndLimits(t *testing.T) {
	srv, authStore, _ := newTestServer(t)
	ts := httptest.NewServer(securityHeaders(srv.appMux()))
	defer ts.Close()

	_, tok, err := authStore.Pair(authStore.PairingToken(), "WSPhone", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/ws"

	// 1. Foreign Origin -> rejected
	hdrBadOrig := http.Header{
		"Authorization": []string{"Bearer " + tok},
		"Origin":        []string{"https://evil.example.com"},
	}
	if _, resp, err := websocket.DefaultDialer.Dial(wsURL, hdrBadOrig); err == nil {
		t.Fatal("expected foreign Origin WS upgrade to fail")
	} else if resp != nil && resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign origin, got %d", resp.StatusCode)
	}

	// 2. Valid Origin + Bearer -> connects, unknown command returns toast error, oversized closes conn
	hdrOK := http.Header{
		"Authorization": []string{"Bearer " + tok},
		"Origin":        []string{ts.URL},
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdrOK)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	// Read initial messages until "init"
	for i := 0; i < 4; i++ {
		_, b, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read init: %v", err)
		}
		if bytes.Contains(b, []byte(`"type":"init"`)) {
			break
		}
	}

	// Unknown command -> returns toast error
	if err := conn.WriteJSON(map[string]any{"type": "totally_unknown"}); err != nil {
		t.Fatal(err)
	}
	foundToast := false
	for i := 0; i < 4; i++ {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read toast: %v", err)
		}
		if bytes.Contains(msgBytes, []byte("Unknown command")) {
			foundToast = true
			break
		}
	}
	if !foundToast {
		t.Fatal("expected Unknown command toast")
	}

	// Oversized message (>64 KiB) -> connection closed by server
	big := strings.Repeat("x", 70*1024)
	_ = conn.WriteMessage(websocket.TextMessage, []byte(big))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("expected connection close on oversized WS message")
	}
}
