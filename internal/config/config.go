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
}

type DiscordConfig struct {
	Enabled      bool   `toml:"enabled" json:"enabled"`
	ClientID     string `toml:"client_id" json:"client_id"`
	ClientSecret string `toml:"client_secret" json:"client_secret"`
}

type ServerConfig struct {
	Host           string `toml:"host" json:"host"`
	HTTPSPort      int    `toml:"https_port" json:"https_port"`
	HTTPHelperPort int    `toml:"http_helper_port" json:"http_helper_port"`
	TelemetryMs    int    `toml:"telemetry_ms" json:"telemetry_ms"`
	AllowShellExec bool   `toml:"allow_shell_exec" json:"allow_shell_exec"`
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
	ID      string   `toml:"id" json:"id"`
	Title   string   `toml:"title" json:"title"`
	Columns int      `toml:"columns" json:"columns"`
	Rows    int      `toml:"rows,omitempty" json:"rows,omitempty"`
	Widgets []Widget `toml:"widgets" json:"widgets"`
}

// Widget defines a single panel inside a Dashboard.
// Supported types: "cpu", "ram", "net", "gpu", "procs", "media", "host", "obs_controls", "obs_scenes", "deck_quick".
type Widget struct {
	Type   string `toml:"type" json:"type"`
	Title  string `toml:"title,omitempty" json:"title,omitempty"`
	DeckID string `toml:"deck_id,omitempty" json:"deck_id,omitempty"` // used by "deck_quick"
	X      int    `toml:"x,omitempty" json:"x,omitempty"`             // 1-based column start
	Y      int    `toml:"y,omitempty" json:"y,omitempty"`             // 1-based row start
	W      int    `toml:"w,omitempty" json:"w,omitempty"`             // column span
	H      int    `toml:"h,omitempty" json:"h,omitempty"`             // row span
	Span   int    `toml:"span,omitempty" json:"span,omitempty"`       // legacy alias for W
	Rows   int    `toml:"rows,omitempty" json:"rows,omitempty"`       // legacy alias for H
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
	ID      string `toml:"id" json:"id"`
	Label   string `toml:"label" json:"label"`
	Sub     string `toml:"sub,omitempty" json:"sub,omitempty"`
	Icon    string `toml:"icon,omitempty" json:"icon,omitempty"`
	Color   string `toml:"color,omitempty" json:"color,omitempty"`
	Kind    string `toml:"kind" json:"kind"` // hyprctl, shell, audio, media, workspace
	Command string `toml:"command" json:"command"`
	X       int    `toml:"x,omitempty" json:"x,omitempty"`
	Y       int    `toml:"y,omitempty" json:"y,omitempty"`
	W       int    `toml:"w,omitempty" json:"w,omitempty"`
	H       int    `toml:"h,omitempty" json:"h,omitempty"`
	Span    int    `toml:"span,omitempty" json:"span,omitempty"`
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
			Host:           "0.0.0.0",
			HTTPSPort:      8443,
			HTTPHelperPort: 8442,
			TelemetryMs:    1500,
			AllowShellExec: true,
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

func (s *Store) Save(cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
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
