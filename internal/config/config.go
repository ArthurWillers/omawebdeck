package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/BurntSushi/toml"
)

// Config holds all OmaWebDeck runtime, dashboard, and deck settings.
type Config struct {
	Server     ServerConfig  `toml:"server" json:"server"`
	Theme      ThemeConfig   `toml:"theme" json:"theme"`
	Webcam     WebcamConfig  `toml:"webcam" json:"webcam"`
	Discord    DiscordConfig `toml:"discord" json:"discord"`
	Dashboards []Dashboard   `toml:"dashboards" json:"dashboards"`
	Pages      []Page        `toml:"pages" json:"pages"`
	Rules      []Rule        `toml:"rules,omitempty" json:"rules,omitempty"`
}

// Rule defines a local context-switching rule ("When -> Then") with polite 3s confirmation.
type Rule struct {
	ID          string `toml:"id" json:"id"`
	Name        string `toml:"name" json:"name"`
	Trigger     string `toml:"trigger" json:"trigger"`         // obs_live, mic_active, night, media_playing
	TargetType  string `toml:"target_type" json:"target_type"` // dashboard, page
	TargetID    string `toml:"target_id" json:"target_id"`
	Enabled     bool   `toml:"enabled" json:"enabled"`
	Priority    int    `toml:"priority,omitempty" json:"priority,omitempty"`
	WhileActive bool   `toml:"while_active,omitempty" json:"while_active,omitempty"`
}

type DiscordConfig struct {
	Enabled         bool   `toml:"enabled" json:"enabled"`
	ClientID        string `toml:"client_id" json:"client_id"`
	ClientSecret    string `toml:"client_secret" json:"client_secret,omitempty" secret:"true"`
	ClientSecretSet bool   `toml:"-" json:"client_secret_set,omitempty"`
}

type ServerConfig struct {
	Host            string `toml:"host" json:"host"`
	HTTPSPort       int    `toml:"https_port" json:"https_port"`
	HTTPHelperPort  int    `toml:"http_helper_port" json:"http_helper_port"`
	TelemetryMs     int    `toml:"telemetry_ms" json:"telemetry_ms"`
	AllowShellExec  bool   `toml:"allow_shell_exec" json:"allow_shell_exec"`
	TokenTTLDays    int    `toml:"token_ttl_days" json:"token_ttl_days"`
	WSIdleHours     int    `toml:"ws_idle_hours" json:"ws_idle_hours"`
	ShellTimeoutSec int    `toml:"shell_timeout_sec" json:"shell_timeout_sec"`
}

type ThemeConfig struct {
	Mode       string `toml:"mode" json:"mode"`
	Fallback   string `toml:"fallback" json:"fallback"`
	OLEDBlack  bool   `toml:"oled_black" json:"oled_black"`
	FontFamily string `toml:"font_family" json:"font_family"`
}

type WebcamConfig struct {
	Enabled      bool   `toml:"enabled" json:"enabled"`
	Mode         string `toml:"mode" json:"mode"`
	VDOStreamID  string `toml:"vdo_stream_id" json:"vdo_stream_id"`
	Device       string `toml:"device" json:"device"`
	Width        int    `toml:"width" json:"width"`
	Height       int    `toml:"height" json:"height"`
	FPS          int    `toml:"fps" json:"fps"`
	PixelFormat  string `toml:"pixel_format" json:"pixel_format"`
	FFmpegBinary string `toml:"ffmpeg_binary" json:"ffmpeg_binary"`
}

// Dashboard defines a configurable zero-scroll landscape dashboard tab.
type Dashboard struct {
	ID            string   `toml:"id" json:"id"`
	Title         string   `toml:"title" json:"title"`
	Columns       int      `toml:"columns" json:"columns"`
	Rows          int      `toml:"rows,omitempty" json:"rows,omitempty"`
	Icon          string   `toml:"icon,omitempty" json:"icon,omitempty"`
	Hidden        bool     `toml:"hidden,omitempty" json:"hidden,omitempty"`
	IsHome        bool     `toml:"is_home,omitempty" json:"is_home,omitempty"`
	ReturnHomeSec int      `toml:"return_home_sec,omitempty" json:"return_home_sec,omitempty"`
	Widgets       []Widget `toml:"widgets" json:"widgets"`
}

// Widget defines a single panel inside a Dashboard.
// Supported types: "cpu", "ram", "net", "gpu", "procs", "media", "host", "obs_controls", "obs_scenes", "discord_voice", "deck_quick", "clock", "pomodoro", "disks", "summary", "phone_battery".
type Widget struct {
	Type          string `toml:"type" json:"type"`
	Title         string `toml:"title,omitempty" json:"title,omitempty"`
	DeckID        string `toml:"deck_id,omitempty" json:"deck_id,omitempty"` // used by "deck_quick"
	HideLandscape bool   `toml:"hide_landscape,omitempty" json:"hide_landscape,omitempty"`
	X             int    `toml:"x,omitempty" json:"x,omitempty"`       // 1-based column start
	Y             int    `toml:"y,omitempty" json:"y,omitempty"`       // 1-based row start
	W             int    `toml:"w,omitempty" json:"w,omitempty"`       // column span
	H             int    `toml:"h,omitempty" json:"h,omitempty"`       // row span
	Span          int    `toml:"span,omitempty" json:"span,omitempty"` // legacy alias for W
	Rows          int    `toml:"rows,omitempty" json:"rows,omitempty"` // legacy alias for H
}

// Page defines a configurable Deck tab of action buttons.
type Page struct {
	ID      string   `toml:"id" json:"id"`
	Title   string   `toml:"title" json:"title"`
	Columns int      `toml:"columns" json:"columns"`
	Rows    int      `toml:"rows,omitempty" json:"rows,omitempty"`
	Buttons []Button `toml:"buttons" json:"buttons"`
}

type Button struct {
	ID          string `toml:"id" json:"id"`
	Label       string `toml:"label" json:"label"`
	Sub         string `toml:"sub,omitempty" json:"sub,omitempty"`
	Icon        string `toml:"icon,omitempty" json:"icon,omitempty"`
	Color       string `toml:"color,omitempty" json:"color,omitempty"`
	Kind        string `toml:"kind" json:"kind"` // hyprctl, shell, audio, media, workspace
	Command     string `toml:"command" json:"command"`
	LongKind    string `toml:"long_kind,omitempty" json:"long_kind,omitempty"`
	LongCommand string `toml:"long_command,omitempty" json:"long_command,omitempty"`
	Repeat      bool   `toml:"repeat,omitempty" json:"repeat,omitempty"`
	X           int    `toml:"x,omitempty" json:"x,omitempty"`
	Y           int    `toml:"y,omitempty" json:"y,omitempty"`
	W           int    `toml:"w,omitempty" json:"w,omitempty"`
	H           int    `toml:"h,omitempty" json:"h,omitempty"`
	Span        int    `toml:"span,omitempty" json:"span,omitempty"`
}

// Store provides thread-safe access and persistence for Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func randomStreamID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "owd_" + hex.EncodeToString(b)
}

func DefaultDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "omawebdeck")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".omawebdeck"
	}
	return filepath.Join(home, ".config", "omawebdeck")
}

func DefaultPath() string {
	return filepath.Join(DefaultDir(), "config.toml")
}

func Default() Config {
	return Config{
		Server: ServerConfig{
			Host:            "0.0.0.0",
			HTTPSPort:       8443,
			HTTPHelperPort:  8442,
			TelemetryMs:     1500,
			AllowShellExec:  true,
			TokenTTLDays:    90,
			WSIdleHours:     12,
			ShellTimeoutSec: 30,
		},
		Theme: ThemeConfig{
			Mode:       "auto",
			Fallback:   "kanagawa",
			OLEDBlack:  false,
			FontFamily: "JetBrains Mono",
		},
		Webcam: WebcamConfig{
			Enabled:      true,
			Mode:         "native",
			VDOStreamID:  randomStreamID(),
			Device:       "auto",
			Width:        1920,
			Height:       1080,
			FPS:          30,
			PixelFormat:  "yuyv422",
			FFmpegBinary: "ffmpeg",
		},
		Dashboards: []Dashboard{
			{
				ID:      "home",
				Title:   "HOME",
				Columns: 12,
				Rows:    6,
				Widgets: []Widget{
					{Type: "cpu", X: 1, Y: 1, W: 3, H: 3},
					{Type: "ram", X: 4, Y: 1, W: 3, H: 3},
					{Type: "net", X: 1, Y: 4, W: 3, H: 3},
					{Type: "media", X: 4, Y: 4, W: 3, H: 3},
					{Type: "deck_quick", DeckID: "deck", X: 7, Y: 1, W: 6, H: 6},
				},
			},
			{
				ID:      "sys",
				Title:   "SYS",
				Columns: 3,
				Widgets: []Widget{
					{Type: "cpu"},
					{Type: "ram"},
					{Type: "net"},
					{Type: "gpu"},
					{Type: "procs"},
					{Type: "host"},
				},
			},
			{
				ID:      "obs",
				Title:   "OBS",
				Columns: 2,
				Widgets: []Widget{
					{Type: "obs_controls"},
					{Type: "obs_scenes"},
				},
			},
		},
		Pages: []Page{
			{
				ID:      "deck",
				Title:   "DECK",
				Columns: 3,
				Buttons: []Button{
					{ID: "lock", Label: "LOCK", Sub: "System", Icon: "lock", Color: "yellow", Kind: "shell", Command: "omarchy-system-lock || loginctl lock-session"},
					{ID: "nightlight", Label: "NIGHTLIGHT", Sub: "Omarchy", Icon: "moon", Color: "orange", Kind: "shell", Command: "omarchy-toggle-nightlight"},
					{ID: "idle", Label: "IDLE LOCK", Sub: "Omarchy", Icon: "coffee", Color: "green", Kind: "shell", Command: "omarchy-toggle-idle"},

					{ID: "float", Label: "FLOAT WIN", Sub: "Hyprland", Icon: "layers", Color: "blue", Kind: "hyprctl", Command: `hl.dsp.window.float({ action = "toggle" })`},
					{ID: "full", Label: "FULLSCREEN", Sub: "Hyprland", Icon: "maximize", Color: "accent", Kind: "hyprctl", Command: `hl.dsp.window.fullscreen({ mode = "maximized", action = "toggle" })`},
					{ID: "close", Label: "CLOSE WIN", Sub: "Hyprland", Icon: "x", Color: "red", Kind: "hyprctl", Command: "hl.dsp.window.close()"},
				},
			},
		},
	}
}

func LoadOrCreate(path string) (*Store, error) {
	if path == "" {
		path = DefaultPath()
	}
	s := &Store{path: path, cfg: Default()}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := s.Save(s.cfg); err != nil {
			return nil, fmt.Errorf("create default config: %w", err)
		}
		return s, nil
	}

	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) Reload() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", s.path, err)
	}
	cfg := Default()
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err == nil {
		if _, hasPages := raw["pages"]; hasPages {
			cfg.Pages = nil
		}
		if _, hasDash := raw["dashboards"]; hasDash {
			cfg.Dashboards = nil
		}
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", s.path, err)
	}
	if cfg.Server.HTTPSPort <= 0 {
		cfg.Server.HTTPSPort = 8443
	}
	if cfg.Server.TelemetryMs < 250 {
		cfg.Server.TelemetryMs = 1500
	}
	if cfg.Server.TokenTTLDays <= 0 {
		cfg.Server.TokenTTLDays = 90
	}
	if cfg.Server.WSIdleHours <= 0 {
		cfg.Server.WSIdleHours = 12
	}
	if cfg.Server.ShellTimeoutSec <= 0 {
		cfg.Server.ShellTimeoutSec = 30
	}
	if cfg.Webcam.FFmpegBinary == "" {
		cfg.Webcam.FFmpegBinary = "ffmpeg"
	}
	if cfg.Webcam.PixelFormat == "" {
		cfg.Webcam.PixelFormat = "yuyv422"
	}
	if cfg.Webcam.Mode == "" {
		cfg.Webcam.Mode = "native"
	}
	if cfg.Webcam.VDOStreamID == "" {
		cfg.Webcam.VDOStreamID = randomStreamID()
	}

	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

// Redacted returns a copy of Config safe for API responses and WebSocket broadcasts,
// stripping all secret fields (such as Discord.ClientSecret).
func (c Config) Redacted() Config {
	c.Discord.ClientSecretSet = c.Discord.ClientSecret != ""
	c.Discord.ClientSecret = ""
	return c
}

// GetRedacted returns a thread-safe redacted copy of the current Config.
func (s *Store) GetRedacted() Config {
	return s.Get().Redacted()
}

func (s *Store) Save(cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	// Preserve existing ClientSecret if omitted in an API update
	s.mu.RLock()
	existingSecret := s.cfg.Discord.ClientSecret
	s.mu.RUnlock()
	if cfg.Discord.ClientSecret == "" && existingSecret != "" {
		cfg.Discord.ClientSecret = existingSecret
	}
	cfg.Discord.ClientSecretSet = false

	// Rotate backups (up to 3) before overwriting an existing config
	if _, err := os.Stat(s.path); err == nil {
		s.rotateBackups()
	}

	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

func (s *Store) rotateBackups() {
	const maxBackups = 3
	for i := maxBackups; i >= 2; i-- {
		prev := fmt.Sprintf("%s.bak.%d", s.path, i-1)
		next := fmt.Sprintf("%s.bak.%d", s.path, i)
		if _, err := os.Stat(prev); err == nil {
			_ = os.Rename(prev, next)
		}
	}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = os.WriteFile(s.path+".bak.1", data, 0o600)
	}
}

// HasBackup reports whether at least one config backup exists.
func (s *Store) HasBackup() bool {
	_, err := os.Stat(s.path + ".bak.1")
	return err == nil
}

// RestoreBackup restores the most recent backup (config.toml.bak.1) and reloads it.
func (s *Store) RestoreBackup() error {
	bak := s.path + ".bak.1"
	data, err := os.ReadFile(bak)
	if err != nil {
		return fmt.Errorf("no backup available: %w", err)
	}
	var testCfg Config
	if _, err := toml.Decode(string(data), &testCfg); err != nil {
		return fmt.Errorf("backup is invalid TOML: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return s.Reload()
}

// EnsureSecurePermissions audits sensitive files and directories under dir,
// tightening overly broad permissions to 0700 (dirs) / 0600 (files).
func EnsureSecurePermissions(dir string) []string {
	var fixed []string
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if info.Mode().Perm()&0o077 != 0 {
			if os.Chmod(dir, 0o700) == nil {
				fixed = append(fixed, dir+" (0700)")
			}
		}
	}
	certsDir := filepath.Join(dir, "certs")
	if info, err := os.Stat(certsDir); err == nil && info.IsDir() {
		if info.Mode().Perm()&0o077 != 0 {
			if os.Chmod(certsDir, 0o700) == nil {
				fixed = append(fixed, certsDir+" (0700)")
			}
		}
	}
	sensitiveFiles := []string{
		filepath.Join(dir, "config.toml"),
		filepath.Join(dir, "config.toml.bak.1"),
		filepath.Join(dir, "config.toml.bak.2"),
		filepath.Join(dir, "config.toml.bak.3"),
		filepath.Join(dir, "devices.json"),
		filepath.Join(dir, "cli.token"),
		filepath.Join(dir, "discord_token.json"),
		filepath.Join(dir, "audit.log"),
		filepath.Join(certsDir, "ca.key"),
		filepath.Join(certsDir, "server.key"),
	}
	for _, p := range sensitiveFiles {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Mode().Perm()&0o077 != 0 {
			if os.Chmod(p, 0o600) == nil {
				fixed = append(fixed, p+" (0600)")
			}
		}
	}
	return fixed
}

// FindButton looks up a configured button by ID so actions cannot execute arbitrary commands.
func (s *Store) FindButton(id string) (Button, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.cfg.Pages {
		for _, b := range p.Buttons {
			if b.ID == id {
				return b, true
			}
		}
	}
	return Button{}, false
}
