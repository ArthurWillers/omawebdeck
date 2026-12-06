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

// Config holds all OmaWebDeck runtime and deck settings.
type Config struct {
	Server ServerConfig `toml:"server" json:"server"`
	Theme  ThemeConfig  `toml:"theme" json:"theme"`
	Webcam WebcamConfig `toml:"webcam" json:"webcam"`
	Pages  []Page       `toml:"pages" json:"pages"`
}

type ServerConfig struct {
	Host            string `toml:"host" json:"host"`
	HTTPSPort       int    `toml:"https_port" json:"https_port"`
	HTTPHelperPort  int    `toml:"http_helper_port" json:"http_helper_port"`
	TelemetryMs     int    `toml:"telemetry_ms" json:"telemetry_ms"`
	AllowShellExec  bool   `toml:"allow_shell_exec" json:"allow_shell_exec"`
}

type ThemeConfig struct {
	// Mode: "auto" (follows Omarchy if present, otherwise fallback), "omarchy", or a preset slug.
	Mode       string `toml:"mode" json:"mode"`
	Fallback   string `toml:"fallback" json:"fallback"`
	OLEDBlack  bool   `toml:"oled_black" json:"oled_black"`
	FontFamily string `toml:"font_family" json:"font_family"`
}

type WebcamConfig struct {
	Enabled      bool   `toml:"enabled" json:"enabled"`
	Mode         string `toml:"mode" json:"mode"`                   // "vdoninja" (4K via OBS) or "native" (v4l2loopback)
	VDOStreamID  string `toml:"vdo_stream_id" json:"vdo_stream_id"` // persistent private VDO.Ninja stream ID
	Device       string `toml:"device" json:"device"`               // e.g. "/dev/video10" or "auto"
	Width        int    `toml:"width" json:"width"`
	Height       int    `toml:"height" json:"height"`
	FPS          int    `toml:"fps" json:"fps"`
	PixelFormat  string `toml:"pixel_format" json:"pixel_format"` // yuyv422 or yuv420p
	FFmpegBinary string `toml:"ffmpeg_binary" json:"ffmpeg_binary"`
}

func randomStreamID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "owd_" + hex.EncodeToString(b)
}

type Page struct {
	ID      string   `toml:"id" json:"id"`
	Title   string   `toml:"title" json:"title"`
	Columns int      `toml:"columns" json:"columns"`
	Buttons []Button `toml:"buttons" json:"buttons"`
}

type Button struct {
	ID      string `toml:"id" json:"id"`
	Label   string `toml:"label" json:"label"`
	Sub     string `toml:"sub,omitempty" json:"sub,omitempty"`
	Icon    string `toml:"icon,omitempty" json:"icon,omitempty"`
	Color   string `toml:"color,omitempty" json:"color,omitempty"` // accent, red, green, yellow, blue, cyan, magenta, orange
	Kind    string `toml:"kind" json:"kind"`                       // hyprctl, shell, audio, workspace, webcam_toggle
	Command string `toml:"command" json:"command"`
	Span    int    `toml:"span,omitempty" json:"span,omitempty"`
}

// Store provides thread-safe access and persistence for Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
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
		Pages: []Page{
			{
				ID:      "main",
				Title:   "DECK",
				Columns: 4,
				Buttons: []Button{
					{ID: "term", Label: "TERMINAL", Sub: "Super+Return", Icon: "terminal", Color: "accent", Kind: "shell", Command: "xdg-terminal-exec || ghostty || alacritty || kitty"},
					{ID: "browser", Label: "BROWSER", Sub: "Web", Icon: "globe", Color: "blue", Kind: "shell", Command: "xdg-open https:// || brave || chromium || firefox"},
					{ID: "menu", Label: "OMARCHY MENU", Sub: "Super+Alt+Space", Icon: "search", Color: "cyan", Kind: "hyprctl", Command: `hl.dsp.global("omarchy:menu.root")`},
					{ID: "lock", Label: "LOCK", Sub: "Omarchy", Icon: "lock", Color: "yellow", Kind: "shell", Command: "omarchy-system-lock || loginctl lock-session"},

					{ID: "ws1", Label: "WS 01", Sub: "Workspace 1", Icon: "grid", Color: "blue", Kind: "workspace", Command: "1"},
					{ID: "ws2", Label: "WS 02", Sub: "Workspace 2", Icon: "grid", Color: "cyan", Kind: "workspace", Command: "2"},
					{ID: "ws3", Label: "WS 03", Sub: "Workspace 3", Icon: "grid", Color: "green", Kind: "workspace", Command: "3"},
					{ID: "ws4", Label: "WS 04", Sub: "Workspace 4", Icon: "grid", Color: "magenta", Kind: "workspace", Command: "4"},

					{ID: "shot", Label: "SCREENSHOT", Sub: "Region → Copy", Icon: "camera", Color: "orange", Kind: "shell", Command: "omarchy capture screenshot region copy"},
					{ID: "mute-mic", Label: "MIC MUTE", Sub: "PipeWire", Icon: "mic", Color: "red", Kind: "audio", Command: "toggle-mic"},
					{ID: "mute-out", Label: "MUTE OUT", Sub: "PipeWire", Icon: "volume", Color: "yellow", Kind: "audio", Command: "toggle-sink"},
					{ID: "full", Label: "FULLSCREEN", Sub: "Hyprland", Icon: "maximize", Color: "accent", Kind: "hyprctl", Command: `hl.dsp.window.fullscreen({ mode = "maximized", action = "toggle" })`},
				},
			},
			{
				ID:      "omarchy",
				Title:   "OMARCHY",
				Columns: 3,
				Buttons: []Button{
					{ID: "theme-pick", Label: "THEMES", Sub: "Switcher", Icon: "palette", Color: "magenta", Kind: "shell", Command: "omarchy theme switcher"},
					{ID: "bg-next", Label: "NEXT WALL", Sub: "Wallpaper", Icon: "image", Color: "cyan", Kind: "shell", Command: "omarchy theme bg next"},
					{ID: "nightlight", Label: "NIGHTLIGHT", Sub: "Toggle", Icon: "moon", Color: "orange", Kind: "shell", Command: "omarchy-toggle-nightlight"},
					{ID: "idle", Label: "IDLE LOCK", Sub: "Toggle", Icon: "coffee", Color: "green", Kind: "shell", Command: "omarchy-toggle-idle"},
					{ID: "float", Label: "FLOAT WIN", Sub: "Hyprland", Icon: "layers", Color: "blue", Kind: "hyprctl", Command: `hl.dsp.window.float({ action = "toggle" })`},
					{ID: "close", Label: "CLOSE WIN", Sub: "Hyprland", Icon: "x", Color: "red", Kind: "hyprctl", Command: `hl.dsp.window.close()`},
				},
			},
			{
				ID:      "media",
				Title:   "MEDIA",
				Columns: 3,
				Buttons: []Button{
					{ID: "m-prev", Label: "PREV", Sub: "Track", Icon: "volume", Color: "cyan", Kind: "media", Command: "prev"},
					{ID: "m-play", Label: "PLAY/PAUSE", Sub: "MPRIS", Icon: "volume", Color: "accent", Kind: "media", Command: "play-pause"},
					{ID: "m-next", Label: "NEXT", Sub: "Track", Icon: "volume", Color: "cyan", Kind: "media", Command: "next"},
					{ID: "m-vdown", Label: "VOL -5%", Sub: "PipeWire", Icon: "volume", Color: "blue", Kind: "audio", Command: "vol-down"},
					{ID: "m-mute", Label: "MUTE OUT", Sub: "PipeWire", Icon: "volume", Color: "yellow", Kind: "audio", Command: "toggle-sink"},
					{ID: "m-vup", Label: "VOL +5%", Sub: "PipeWire", Icon: "volume", Color: "blue", Kind: "audio", Command: "vol-up"},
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
	// Clear default pages if user defines pages in TOML
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err == nil {
		if _, hasPages := raw["pages"]; hasPages {
			cfg.Pages = nil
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
		cfg.Webcam.Mode = "vdoninja"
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
