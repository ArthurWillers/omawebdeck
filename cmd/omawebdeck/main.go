package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/avw/omawebdeck/internal/config"
	"github.com/avw/omawebdeck/internal/server"
	"github.com/avw/omawebdeck/internal/theme"
	"github.com/avw/omawebdeck/internal/tlsutil"
	"github.com/avw/omawebdeck/internal/webcam"
)

const version = "0.1.0"

func main() {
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

	tlsDir := filepath.Join(filepath.Dir(store.Path()), "certs")
	bundle, err := tlsutil.Ensure(tlsDir)
	if err != nil {
		log.Fatalf("tls setup error: %v", err)
	}

	themeMgr := theme.NewManager(store)
	camMgr := webcam.NewManager(store)
	srv := server.New(store, bundle, themeMgr, camMgr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go themeMgr.Watch(ctx)

	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Printf(" OMAWEBDECK v%s\n", version)
	fmt.Println("────────────────────────────────────────────────────────")
	fmt.Printf(" Deck (HTTPS / iPhone) : %s\n", srv.HTTPSURL())
	fmt.Printf(" Setup & QR (Desktop)  : %s/setup\n", srv.HTTPSURL())
	if store.Get().Server.HTTPHelperPort > 0 {
		fmt.Printf(" iOS CA Helper (HTTP)  : %s\n", srv.HTTPHelperURL())
	}
	fmt.Printf(" Config                : %s\n", store.Path())
	fmt.Printf(" Theme                 : %s (%s)\n", themeMgr.Current().Name, themeMgr.Current().Source)
	camSt := camMgr.Status()
	fmt.Printf(" Webcam device         : %s (ready=%v, ffmpeg=%v)\n", camSt.Device, camSt.DeviceReady, camSt.FFmpegReady)
	fmt.Println("────────────────────────────────────────────────────────")

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func runInit() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("init failed: %v", err)
	}
	fmt.Printf("Config ready at %s\n", store.Path())
}

func runStatus() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfg := store.Get().Server
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d/api/info", cfg.HTTPSPort))
	if err != nil {
		log.Fatalf("omawebdeck server not reachable on :%d (%v)", cfg.HTTPSPort, err)
	}
	defer resp.Body.Close()
	_, _ = os.Stdout.ReadFrom(resp.Body)
}

func runReloadConfig() {
	store, err := config.LoadOrCreate("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	cfg := store.Get().Server
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Post(fmt.Sprintf("https://127.0.0.1:%d/api/config/reload", cfg.HTTPSPort), "application/json", nil)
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
	cfg := store.Get().Server
	client := &http.Client{
		Timeout: 1500 * time.Millisecond,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	url := fmt.Sprintf("https://127.0.0.1:%d/api/theme/reload", cfg.HTTPSPort)
	resp, err := client.Post(url, "application/json", nil)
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
  omawebdeck status            Print live JSON status (URLs, theme, webcam)
  omawebdeck reload            Reload config.toml from disk and push live to phones
  omawebdeck install-omarchy   Install optional ~/.config/omarchy/hooks/theme-set.d hook
  omawebdeck reload-theme      Notify a running OmaWebDeck instance to reload theme
  omawebdeck version           Print version`)
}
