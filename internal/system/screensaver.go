package system

import (
	"context"
	"os/exec"
	"time"
)

const systemScreensaverBin = "/usr/lib/omarchy-screensaver/omarchy-screensaver"

// ReadScreensaverActive reports whether Omarchy's screensaver is currently running on the host.
func ReadScreensaverActive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	return exec.CommandContext(ctx, "pgrep", "-f", systemScreensaverBin).Run() == nil
}

// SetScreensaver starts, stops, or toggles Omarchy's screensaver on the host.
func SetScreensaver(mode string) (bool, error) {
	active := ReadScreensaverActive()
	wantStart := false
	switch mode {
	case "start":
		wantStart = true
	case "stop":
		wantStart = false
	default:
		wantStart = !active
	}

	if wantStart {
		if !active {
			bin, err := exec.LookPath("omarchy-launch-screensaver")
			if err != nil {
				bin = systemScreensaverBin
			}
			cmd := exec.Command(bin, "force")
			if err := cmd.Start(); err != nil {
				return false, err
			}
			go func() { _ = cmd.Wait() }()
		}
		return true, nil
	}

	if active {
		_ = exec.Command("pkill", "-f", systemScreensaverBin).Run()
	}
	return false, nil
}
