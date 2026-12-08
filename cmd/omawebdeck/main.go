package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/avw/omawebdeck/internal/audit"
	"github.com/avw/omawebdeck/internal/auth"
	"github.com/avw/omawebdeck/internal/config"
	"github.com/avw/omawebdeck/internal/server"
	"github.com/avw/omawebdeck/internal/theme"
	"github.com/avw/omawebdeck/internal/tlsutil"
	"github.com/avw/omawebdeck/internal/webcam"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/sys/unix"
)

const version = "0.1.0"

func main() {
	hardenProcess()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Printf("omawebdeck v%s\n", version)
			return
		case "init":
			runInit()
			return
		case "status":
			runStatus()
			return
		case "reload":
			runReloadConfig()
			return
		case "reload-theme":
			runReloadTheme()
			return
		case "rotate-ca":
			runRotateCA()
			return
		case "recovery":
			runRecoverySetup()
			return
		case "pair-qr":
			runPairQR()
			return
		case "install-omarchy":
			runInstallOmarchy()
			return
		case "help", "--help", "-h":
			printUsage()
			return
		}
	}

	cfgPath := flag.String("config", "", "Path to config.toml (default: ~/.config/omawebdeck/config.toml)")
	flag.Parse()

	store, err := config.LoadOrCreate(*cfgPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfgDir := filepath.Dir(store.Path())

	if fixed := config.EnsureSecurePermissions(cfgDir); len(fixed) > 0 {
		log.Printf("[security] tightened permissions: %s", strings.Join(fixed, ", "))
	}

	tlsDir := filepath.Join(cfgDir, "certs")
	bundle, err := tlsutil.Ensure(tlsDir)
	if err != nil {
		log.Fatalf("tls setup error: %v", err)
	}
	if time.Until(bundle.CANotAfter) < 90*24*time.Hour {
		days := int(time.Until(bundle.CANotAfter).Hours() / 24)
		log.Printf("[tls] WARNING: Local CA expires in %d days — run 'omawebdeck rotate-ca'", days)
	}

	authStore, err := auth.NewStore(cfgDir, store.Get().Server.TokenTTLDays)
	if err != nil {
		log.Fatalf("auth setup error: %v", err)
	}
	if authStore.NeedsRecoverySetup() {
		if isStdinTTY() {
			promptRecoverySetup(authStore)
		} else {
			log.Printf("[security] recovery code not initialized yet — run 'omawebdeck recovery' in a terminal")
		}
	}

	auditLog, err := audit.NewLogger(cfgDir)
	if err != nil {
		log.Fatalf("audit setup error: %v", err)
	}

	themeMgr := theme.NewManager(store)
	camMgr := webcam.NewManager(store)
	srv := server.New(store, bundle, themeMgr, camMgr, authStore, auditLog)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go themeMgr.Watch(ctx)

	pairedCount := len(authStore.List())
	srvCfg := store.Get().Server

	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Printf(" OMAWEBDECK v%s\n", version)
	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Printf(" Deck (HTTPS / iPhone) : %s\n", srv.HTTPSURL())
	fmt.Printf(" Setup & QR (Desktop)  : %s/setup\n", srv.HTTPSURL())
	if srvCfg.HTTPHelperPort > 0 {
		fmt.Printf(" iOS CA Helper (HTTP)  : %s/ca-setup\n", srv.HTTPHelperURL())
	}
	fmt.Printf(" Config                : %s\n", store.Path())
	fmt.Printf(" CA SHA-256            : %s\n", bundle.CAFingerprint)
	fmt.Printf(" Paired devices        : %d\n", pairedCount)
	// Ephemeral pairing token printed ONLY to desktop stdout (never to log files or API)
	fmt.Printf(" Pairing Token (TTY)   : %s\n", authStore.PairingToken())
	fmt.Printf(" Theme                 : %s (%s)\n", themeMgr.Current().Name, themeMgr.Current().Source)
	camSt := camMgr.Status()
	fmt.Printf(" Webcam device         : %s (ready=%v, ffmpeg=%v)\n", camSt.Device, camSt.DeviceReady, camSt.FFmpegReady)
	if srvCfg.Host == "0.0.0.0" && len(bundle.LocalIPs) > 1 {
		fmt.Printf(" Network bind warning  : listening on all interfaces (%s)\n", strings.Join(bundle.LocalIPs, ", "))
	}
	fmt.Println("────────────────────────────────────────────────────────")

	auditLog.Log("system", "127.0.0.1", "server_start", fmt.Sprintf("https=%d paired=%d", srvCfg.HTTPSPort, pairedCount), true)

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// hardenProcess disables core dumps and ptrace attachment so in-memory secrets cannot be dumped.
func hardenProcess() {
	_ = unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0})
	_ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
}

func isStdinTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func promptRecoverySetup(authStore *auth.Store) {
	code, err := authStore.InitRecoveryCode()
	if err != nil {
		log.Printf("[security] recovery init failed: %v", err)
		return
	}
	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Println(" ONE-TIME RECOVERY CODE (write this down safely!)")
	fmt.Printf("   %s\n", code)
	fmt.Println(" This is the ONLY way to recover access if all devices are lost")
	fmt.Println(" (otherwise delete ~/.config/omawebdeck/devices.json on desktop).")
	fmt.Println("────────────────────────────────────────────────────────")

	reader := bufio.NewReader(os.Stdin)
	for attempts := 0; attempts < 3; attempts++ {
		fmt.Print("Re-type recovery code to confirm: ")
		line, _ := reader.ReadString('\n')
		if authStore.VerifyRecoveryCode(line) {
			fmt.Println("Recovery code confirmed.")
			return
		}
		fmt.Println("Code did not match. Please try again.")
	}
	fmt.Println("Proceeding — you can re-generate a recovery code later with 'omawebdeck recovery'.")
}

func runInit() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("init failed: %v", err)
	}
	cfgDir := filepath.Dir(store.Path())
	config.EnsureSecurePermissions(cfgDir)
	authStore, err := auth.NewStore(cfgDir, store.Get().Server.TokenTTLDays)
	if err == nil && authStore.NeedsRecoverySetup() && isStdinTTY() {
		promptRecoverySetup(authStore)
	}
	fmt.Printf("Config ready at %s\n", store.Path())
}

func runRecoverySetup() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfgDir := filepath.Dir(store.Path())
	authStore, err := auth.NewStore(cfgDir, store.Get().Server.TokenTTLDays)
	if err != nil {
		log.Fatalf("auth error: %v", err)
	}
	promptRecoverySetup(authStore)
}

func runPairQR() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfgDir := filepath.Dir(store.Path())
	outPath := filepath.Join(cfgDir, "pair-qr.png")
	if len(os.Args) > 2 && os.Args[2] != "" {
		outPath = os.Args[2]
	}

	// Read pairing token from stdin if provided, otherwise from systemd user journal
	var tok string
	if !isStdinTTY() {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			tok = strings.TrimSpace(scanner.Text())
		}
	}
	if tok == "" {
		log.Fatalf("provide pairing token on stdin")
	}

	_, ips := tlsutil.DiscoverLocalIPs()
	host := "127.0.0.1"
	if len(ips) > 0 {
		host = ips[0]
	}
	url := fmt.Sprintf("https://%s:%d/#pair=%s", host, store.Get().Server.HTTPSPort, tok)
	png, err := qrcode.Encode(url, qrcode.Medium, 256)
	if err != nil {
		log.Fatalf("qr encode: %v", err)
	}
	if err := os.WriteFile(outPath, png, 0o600); err != nil {
		log.Fatalf("write qr: %v", err)
	}
	fmt.Println(outPath)
}

func runRotateCA() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	tlsDir := filepath.Join(filepath.Dir(store.Path()), "certs")
	bundle, backupDir, err := tlsutil.RotateCA(tlsDir)
	if err != nil {
		log.Fatalf("rotate-ca failed: %v", err)
	}
	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Println(" Local CA rotated successfully.")
	fmt.Printf(" Old CA backed up to : %s (0600)\n", backupDir)
	fmt.Printf(" New CA SHA-256      : %s\n", bundle.CAFingerprint)
	fmt.Println("")
	fmt.Println(" Next steps:")
	fmt.Println("  1. Restart omawebdeck: systemctl --user restart omawebdeck.service")
	fmt.Println("  2. On each iPhone, open http://<desktop-ip>:8442/ca-setup")
	fmt.Println("     and install + trust the new OmaWebDeck Local CA certificate.")
	fmt.Println("────────────────────────────────────────────────────────")
}

func newLocalClient() (*http.Client, string, string) {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfgDir := filepath.Dir(store.Path())
	tok, _ := auth.ReadCLIToken(cfgDir)
	base := fmt.Sprintf("https://127.0.0.1:%d", store.Get().Server.HTTPSPort)
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	return client, base, tok
}

func runStatus() {
	client, base, tok := newLocalClient()
	req, _ := http.NewRequest(http.MethodGet, base+"/api/info", nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("omawebdeck server not reachable (%v)", err)
	}
	defer resp.Body.Close()
	_, _ = os.Stdout.ReadFrom(resp.Body)
}

func runReloadConfig() {
	client, base, tok := newLocalClient()
	req, _ := http.NewRequest(http.MethodPost, base+"/api/config/reload", nil)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("reload failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		_, _ = os.Stderr.ReadFrom(resp.Body)
		os.Exit(1)
	}
	fmt.Println("Config reloaded and pushed live to connected clients.")
}

func runReloadTheme() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		os.Exit(0)
	}
	cfgDir := filepath.Dir(store.Path())
	tok, _ := auth.ReadCLIToken(cfgDir)
	client := &http.Client{
		Timeout: 1500 * time.Millisecond,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	url := fmt.Sprintf("https://127.0.0.1:%d/api/theme/reload", store.Get().Server.HTTPSPort)
	req, _ := http.NewRequest(http.MethodPost, url, nil)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		os.Exit(0)
	}
	_ = resp.Body.Close()
}

func runInstallOmarchy() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	hookDir := filepath.Join(home, ".config", "omarchy", "hooks", "theme-set.d")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		log.Fatalf("create hook dir: %v", err)
	}
	hookPath := filepath.Join(hookDir, "omawebdeck-theme-sync")
	hookBody := `#!/bin/bash
# OmaWebDeck Omarchy theme-set hook: notifies a running omawebdeck instance to push the new theme live.
set -u
if command -v omawebdeck >/dev/null 2>&1; then
  omawebdeck reload-theme >/dev/null 2>&1 || true
fi
`
	if err := os.WriteFile(hookPath, []byte(hookBody), 0o755); err != nil {
		log.Fatalf("write hook: %v", err)
	}
	fmt.Printf("Installed Omarchy hook: %s\n", hookPath)
	fmt.Println("Note: OmaWebDeck also watches ~/.local/state/omarchy/current/theme/colors.toml automatically.")
}

func printUsage() {
	fmt.Println(`OmaWebDeck — Turn an old iPhone into a local Omarchy/Hyprland shortcut deck + webcam via Safari.

Usage:
  omawebdeck [--config PATH]   Start the OmaWebDeck server
  omawebdeck init              Create default ~/.config/omawebdeck/config.toml
  omawebdeck recovery          Generate and confirm a one-time recovery code
  omawebdeck rotate-ca         Rotate the local Root CA and server certificate
  omawebdeck status            Print live JSON status (URLs, theme, webcam)
  omawebdeck reload            Reload config.toml from disk and push live to phones
  omawebdeck install-omarchy   Install optional ~/.config/omarchy/hooks/theme-set.d hook
  omawebdeck reload-theme      Notify a running OmaWebDeck instance to reload theme
  omawebdeck version           Print version`)
}
