package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/avw/omawebdeck/internal/config"
)

func TestPresetsAndOLED(t *testing.T) {
	for _, name := range PresetNames() {
		p := GetPreset(name)
		if p.Background == "" || p.Foreground == "" || p.Accent == "" {
			t.Fatalf("preset %q missing core colors", name)
		}
		oled := p.WithOLEDBlack(true)
		if oled.Background != "#000000" || oled.DarkerBackground != "#000000" {
			t.Fatalf("preset %q OLED override failed: %+v", name, oled)
		}
	}
}

func TestOmarchyPaletteLoading(t *testing.T) {
	tmp := t.TempDir()
	themeDir := filepath.Join(tmp, "theme")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "theme.name"), []byte("kanagawa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	colors := `
mode = "dark"
accent = "#dcd7ba"
background = "#1f1f28"
foreground = "#dcd7ba"
red = "#c34043"
`
	if err := os.WriteFile(filepath.Join(themeDir, "colors.toml"), []byte(colors), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OMAWEBDECK_OMARCHY_DIR", tmp)
	pal, detected := resolvePalette(config.ThemeConfig{Mode: "auto", Fallback: "nord"})
	if !detected {
		t.Fatal("expected omarchy palette to be detected")
	}
	if pal.Source != "omarchy" || pal.Name != "kanagawa" || pal.Background != "#1f1f28" {
		t.Fatalf("unexpected palette: %+v", pal)
	}
}
