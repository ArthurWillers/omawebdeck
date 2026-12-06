package system

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type AudioState struct {
	Available  bool `json:"available"`
	Volume     int  `json:"volume"` // 0..150
	Muted      bool `json:"muted"`
	MicVolume  int  `json:"mic_volume"`
	MicMuted   bool `json:"mic_muted"`
}

func ReadAudioState() AudioState {
	if _, err := exec.LookPath("wpctl"); err != nil {
		return AudioState{}
	}
	vol, muted, ok := readWpctlNode("@DEFAULT_AUDIO_SINK@")
	if !ok {
		return AudioState{}
	}
	micVol, micMuted, _ := readWpctlNode("@DEFAULT_AUDIO_SOURCE@")
	return AudioState{
		Available: true,
		Volume:    vol,
		Muted:     muted,
		MicVolume: micVol,
		MicMuted:  micMuted,
	}
}

func readWpctlNode(node string) (int, bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "wpctl", "get-volume", node).Output()
	if err != nil {
		return 0, false, false
	}
	// Example: "Volume: 0.75" or "Volume: 0.50 [MUTED]"
	line := strings.TrimSpace(string(out))
	muted := strings.Contains(line, "[MUTED]")
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, muted, false
	}
	f, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return 0, muted, false
	}
	return int(f*100 + 0.5), muted, true
}

func SetVolume(node string, pct int) error {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "wpctl", "set-volume", node, fmt.Sprintf("%d%%", pct)).Run()
}

func ToggleMute(node string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "wpctl", "set-mute", node, "toggle").Run()
}
