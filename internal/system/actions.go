package system

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/avw/omawebdeck/internal/config"
)

// ExecuteButton runs a configured deck button action.
func ExecuteButton(cfg config.Config, btn config.Button) error {
	switch strings.ToLower(strings.TrimSpace(btn.Kind)) {
	case "workspace":
		ws, err := strconv.Atoi(strings.TrimSpace(btn.Command))
		if err != nil {
			return fmt.Errorf("invalid workspace %q", btn.Command)
		}
		return SwitchWorkspace(ws)

	case "hyprctl":
		return RunHyprctl(btn.Command)

	case "audio":
		switch strings.TrimSpace(btn.Command) {
		case "toggle-sink":
			return ToggleMute("@DEFAULT_AUDIO_SINK@")
		case "toggle-mic":
			return ToggleMute("@DEFAULT_AUDIO_SOURCE@")
		case "vol-up":
			return runCommandGroup(3*time.Second, "wpctl", "set-volume", "-l", "1.0", "@DEFAULT_AUDIO_SINK@", "5%+")
		case "vol-down":
			return runCommandGroup(3*time.Second, "wpctl", "set-volume", "@DEFAULT_AUDIO_SINK@", "5%-")
		default:
			return fmt.Errorf("unknown audio command %q", btn.Command)
		}

	case "media":
		return ControlMedia(btn.Command)

	case "shell":
		if !cfg.Server.AllowShellExec {
			return fmt.Errorf("shell execution is disabled in config.toml")
		}
		timeoutSec := cfg.Server.ShellTimeoutSec
		if timeoutSec <= 0 {
			timeoutSec = 30
		}
		// Run asynchronously with bounded timeout, process-group kill, clean env, and capped output.
		go func() {
			_ = runCommandGroup(time.Duration(timeoutSec)*time.Second, "sh", "-c", btn.Command)
		}()
		return nil

	default:
		return fmt.Errorf("unsupported action kind %q", btn.Kind)
	}
}
