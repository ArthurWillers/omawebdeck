package theme

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/avw/omawebdeck/internal/config"
)

type omarchyColorsTOML struct {
	Mode             string `toml:"mode"`
	Accent           string `toml:"accent"`
	Selection        string `toml:"selection"`
	Muted            string `toml:"muted"`
	Background       string `toml:"background"`
	DarkBackground   string `toml:"dark_background"`
	DarkerBackground string `toml:"darker_background"`
	LighterBg        string `toml:"lighter_background"`
	Foreground       string `toml:"foreground"`
	DarkForeground   string `toml:"dark_foreground"`
	LightForeground  string `toml:"light_foreground"`
	Red              string `toml:"red"`
	Yellow           string `toml:"yellow"`
	Orange           string `toml:"orange"`
	Green            string `toml:"green"`
	Cyan             string `toml:"cyan"`
	Blue             string `toml:"blue"`
	Magenta          string `toml:"magenta"`
}

// Manager resolves the active theme (from Omarchy or preset) and notifies listeners on change.
type Manager struct {
	mu           sync.RWMutex
	cfgStore     *config.Store
	current      Palette
	omarchyFound bool
	lastGen      string
	lastMod      time.Time
	listeners    []func(Palette)
}

func NewManager(store *config.Store) *Manager {
	m := &Manager{cfgStore: store}
	m.Refresh()
	return m
}

func (m *Manager) OnChange(fn func(Palette)) {
	m.mu.Lock()
	m.listeners = append(m.listeners, fn)
	m.mu.Unlock()
}

func (m *Manager) Current() Palette {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

func (m *Manager) OmarchyDetected() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.omarchyFound
}

// DesktopPalette returns Omarchy's active desktop theme (without phone OLED overrides).
func (m *Manager) DesktopPalette() Palette {
	if pal, ok := loadOmarchyPalette(); ok {
		pal.FontFamily = m.Current().FontFamily
		return pal
	}
	return m.Current()
}

// Watch polls Omarchy's theme.generation / colors.toml every second and emits updates on change.
func (m *Manager) Watch(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.Refresh()
		}
	}
}

// Refresh reloads the theme from Omarchy (if mode is auto/omarchy) or config preset.
func (m *Manager) Refresh() bool {
	cfg := m.cfgStore.Get().Theme
	next, detected := resolvePalette(cfg)

	m.mu.Lock()
	changed := next != m.current || detected != m.omarchyFound
	m.current = next
	m.omarchyFound = detected
	listeners := append([]func(Palette){}, m.listeners...)
	m.mu.Unlock()

	if changed {
		for _, fn := range listeners {
			fn(next)
		}
	}
	return changed
}

func resolvePalette(cfg config.ThemeConfig) (Palette, bool) {
	omarchyPal, ok := loadOmarchyPalette()
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = "auto"
	}

	var pal Palette
	switch mode {
	case "auto", "omarchy":
		if ok {
			pal = omarchyPal
		} else {
			pal = GetPreset(cfg.Fallback)
		}
	default:
		pal = GetPreset(mode)
	}

	pal = pal.WithOLEDBlack(cfg.OLEDBlack)
	if cfg.FontFamily != "" {
		pal.FontFamily = cfg.FontFamily
	} else {
		pal.FontFamily = "JetBrains Mono"
	}
	return pal, ok
}

func omarchyCurrentDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var dirs []string
	if env := os.Getenv("OMAWEBDECK_OMARCHY_DIR"); env != "" {
		dirs = append(dirs, env)
	}
	// Omarchy 2.x+ state path
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		dirs = append(dirs, filepath.Join(state, "omarchy", "current"))
	} else {
		dirs = append(dirs, filepath.Join(home, ".local", "state", "omarchy", "current"))
	}
	// Legacy Omarchy path
	if cfgHome := os.Getenv("XDG_CONFIG_HOME"); cfgHome != "" {
		dirs = append(dirs, filepath.Join(cfgHome, "omarchy", "current"))
	} else {
		dirs = append(dirs, filepath.Join(home, ".config", "omarchy", "current"))
	}
	return dirs
}

func loadOmarchyPalette() (Palette, bool) {
	for _, base := range omarchyCurrentDirs() {
		colorsPath := filepath.Join(base, "theme", "colors.toml")
		raw, err := os.ReadFile(colorsPath)
		if err != nil {
			continue
		}
		var c omarchyColorsTOML
		if _, err := toml.Decode(string(raw), &c); err != nil {
			continue
		}
		if c.Background == "" || c.Foreground == "" {
			continue
		}

		name := "omarchy"
		if nameBytes, err := os.ReadFile(filepath.Join(base, "theme.name")); err == nil {
			if n := strings.TrimSpace(string(nameBytes)); n != "" {
				name = n
			}
		}

		pal := Palette{
			Name:             name,
			Source:           "omarchy",
			Mode:             fallbackStr(c.Mode, "dark"),
			Accent:           fallbackStr(c.Accent, c.Blue, "#7aa2f7"),
			Selection:        fallbackStr(c.Selection, c.LighterBg, "#363646"),
			Muted:            fallbackStr(c.Muted, c.DarkForeground, "#54546d"),
			Background:       c.Background,
			DarkBackground:   fallbackStr(c.DarkBackground, c.Background),
			DarkerBackground: fallbackStr(c.DarkerBackground, c.DarkBackground, c.Background),
			LighterBg:        fallbackStr(c.LighterBg, c.Selection, c.Background),
			Foreground:       c.Foreground,
			DarkForeground:   fallbackStr(c.DarkForeground, c.Muted, c.Foreground),
			LightForeground:  fallbackStr(c.LightForeground, c.Foreground),
			Red:              fallbackStr(c.Red, "#f7768e"),
			Yellow:           fallbackStr(c.Yellow, "#e0af68"),
			Orange:           fallbackStr(c.Orange, c.Yellow, "#ff9e64"),
			Green:            fallbackStr(c.Green, "#9ece6a"),
			Cyan:             fallbackStr(c.Cyan, "#7dcfff"),
			Blue:             fallbackStr(c.Blue, c.Accent, "#7aa2f7"),
			Magenta:          fallbackStr(c.Magenta, "#bb9af7"),
		}
		return pal, true
	}
	return Palette{}, false
}

func fallbackStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
