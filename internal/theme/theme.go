package theme

import "strings"

// Palette matches Omarchy's colors.toml semantics so themes map 1:1.
type Palette struct {
	Name             string `json:"name"`
	Source           string `json:"source"` // "omarchy" or "preset"
	Mode             string `json:"mode"`   // "dark" or "light"
	Accent           string `json:"accent"`
	Selection        string `json:"selection"`
	Muted            string `json:"muted"`
	Background       string `json:"background"`
	DarkBackground   string `json:"dark_background"`
	DarkerBackground string `json:"darker_background"`
	LighterBg        string `json:"lighter_background"`
	Foreground       string `json:"foreground"`
	DarkForeground   string `json:"dark_foreground"`
	LightForeground  string `json:"light_foreground"`
	Red              string `json:"red"`
	Yellow           string `json:"yellow"`
	Orange           string `json:"orange"`
	Green            string `json:"green"`
	Cyan             string `json:"cyan"`
	Blue             string `json:"blue"`
	Magenta          string `json:"magenta"`
	FontFamily       string `json:"font_family"`
}

func (p Palette) WithOLEDBlack(enabled bool) Palette {
	if !enabled {
		return p
	}
	p.Background = "#000000"
	p.DarkBackground = "#000000"
	p.DarkerBackground = "#000000"
	p.LighterBg = "#0c0c0e"
	return p
}

// Presets includes popular Omarchy themes so non-Omarchy systems still get the same look.
var Presets = map[string]Palette{
	"kanagawa": {
		Name:             "kanagawa",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#dcd7ba",
		Selection:        "#363646",
		Muted:            "#54546d",
		Background:       "#1f1f28",
		DarkBackground:   "#17171e",
		DarkerBackground: "#111116",
		LighterBg:        "#223249",
		Foreground:       "#dcd7ba",
		DarkForeground:   "#727169",
		LightForeground:  "#c8c093",
		Red:              "#c34043",
		Yellow:           "#c0a36e",
		Orange:           "#c17158",
		Green:            "#76946a",
		Cyan:             "#6a9589",
		Blue:             "#7e9cd8",
		Magenta:          "#957fb8",
	},
	"tokyo-night": {
		Name:             "tokyo-night",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#7aa2f7",
		Selection:        "#33467c",
		Muted:            "#565f89",
		Background:       "#1a1b26",
		DarkBackground:   "#16161e",
		DarkerBackground: "#101014",
		LighterBg:        "#24283b",
		Foreground:       "#c0caf5",
		DarkForeground:   "#565f89",
		LightForeground:  "#a9b1d6",
		Red:              "#f7768e",
		Yellow:           "#e0af68",
		Orange:           "#ff9e64",
		Green:            "#9ece6a",
		Cyan:             "#7dcfff",
		Blue:             "#7aa2f7",
		Magenta:          "#bb9af7",
	},
	"catppuccin": {
		Name:             "catppuccin",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#cba6f7",
		Selection:        "#45475a",
		Muted:            "#6c7086",
		Background:       "#1e1e2e",
		DarkBackground:   "#181825",
		DarkerBackground: "#11111b",
		LighterBg:        "#313244",
		Foreground:       "#cdd6f4",
		DarkForeground:   "#7f849c",
		LightForeground:  "#bac2de",
		Red:              "#f38ba8",
		Yellow:           "#f9e2af",
		Orange:           "#fab387",
		Green:            "#a6e3a1",
		Cyan:             "#94e2d5",
		Blue:             "#89b4fa",
		Magenta:          "#cba6f7",
	},
	"gruvbox": {
		Name:             "gruvbox",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#d79921",
		Selection:        "#504945",
		Muted:            "#7c6f64",
		Background:       "#282828",
		DarkBackground:   "#1d2021",
		DarkerBackground: "#141617",
		LighterBg:        "#3c3836",
		Foreground:       "#ebdbb2",
		DarkForeground:   "#928374",
		LightForeground:  "#d5c4a1",
		Red:              "#cc241d",
		Yellow:           "#d79921",
		Orange:           "#d65d0e",
		Green:            "#98971a",
		Cyan:             "#689d6a",
		Blue:             "#458588",
		Magenta:          "#b16286",
	},
	"nord": {
		Name:             "nord",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#88c0d0",
		Selection:        "#434c5e",
		Muted:            "#616e88",
		Background:       "#2e3440",
		DarkBackground:   "#272c36",
		DarkerBackground: "#1f232b",
		LighterBg:        "#3b4252",
		Foreground:       "#eceff4",
		DarkForeground:   "#7b88a1",
		LightForeground:  "#d8dee9",
		Red:              "#bf616a",
		Yellow:           "#ebcb8b",
		Orange:           "#d08770",
		Green:            "#a3be8c",
		Cyan:             "#88c0d0",
		Blue:             "#81a1c1",
		Magenta:          "#b48ead",
	},
	"rose-pine": {
		Name:             "rose-pine",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#ebbcba",
		Selection:        "#403d52",
		Muted:            "#6e6a86",
		Background:       "#191724",
		DarkBackground:   "#14121e",
		DarkerBackground: "#0e0d16",
		LighterBg:        "#26233a",
		Foreground:       "#e0def4",
		DarkForeground:   "#908caa",
		LightForeground:  "#e0def4",
		Red:              "#eb6f92",
		Yellow:           "#f6c177",
		Orange:           "#ea9a97",
		Green:            "#9ccfd8",
		Cyan:             "#31748f",
		Blue:             "#9ccfd8",
		Magenta:          "#c4a7e7",
	},
	"everforest": {
		Name:             "everforest",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#a7c080",
		Selection:        "#475258",
		Muted:            "#7a8478",
		Background:       "#2d353b",
		DarkBackground:   "#232a2e",
		DarkerBackground: "#1b2024",
		LighterBg:        "#343f44",
		Foreground:       "#d3c6aa",
		DarkForeground:   "#859289",
		LightForeground:  "#d3c6aa",
		Red:              "#e67e80",
		Yellow:           "#dbbc7f",
		Orange:           "#e69875",
		Green:            "#a7c080",
		Cyan:             "#83c092",
		Blue:             "#7fbbb3",
		Magenta:          "#d699b6",
	},
	"oled-pure": {
		Name:             "oled-pure",
		Source:           "preset",
		Mode:             "dark",
		Accent:           "#7aa2f7",
		Selection:        "#1e2029",
		Muted:            "#525866",
		Background:       "#000000",
		DarkBackground:   "#000000",
		DarkerBackground: "#000000",
		LighterBg:        "#0d0f14",
		Foreground:       "#e6e9ef",
		DarkForeground:   "#6b7280",
		LightForeground:  "#c7ccd6",
		Red:              "#f7768e",
		Yellow:           "#e0af68",
		Orange:           "#ff9e64",
		Green:            "#9ece6a",
		Cyan:             "#7dcfff",
		Blue:             "#7aa2f7",
		Magenta:          "#bb9af7",
	},
}

func PresetNames() []string {
	return []string{"kanagawa", "tokyo-night", "catppuccin", "gruvbox", "nord", "rose-pine", "everforest", "oled-pure"}
}

func GetPreset(name string) Palette {
	key := strings.ToLower(strings.TrimSpace(name))
	if p, ok := Presets[key]; ok {
		return p
	}
	return Presets["kanagawa"]
}
