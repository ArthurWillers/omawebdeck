package system

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AudioState struct {
	Available bool `json:"available"`
	Volume    int  `json:"volume"` // 0..100
	Muted     bool `json:"muted"`
	MicVolume int  `json:"mic_volume"`
	MicMuted  bool `json:"mic_muted"`
}

var (
	sinkMu        sync.Mutex
	cachedSink    string
	cachedSinkAt  time.Time
	rePactlPct    = regexp.MustCompile(`(\d+)%`)

	audioBinOnce     sync.Once
	pactlPath        string
	wpctlPath        string
	omarchySinkPath  string
)

func initAudioBins() {
	audioBinOnce.Do(func() {
		pactlPath, _ = exec.LookPath("pactl")
		wpctlPath, _ = exec.LookPath("wpctl")
		omarchySinkPath, _ = exec.LookPath("omarchy-audio-output-sink")
	})
}

// resolveOutputSink resolves Omarchy's physical sink (bypassing omarchy_speaker_tuning DSP)
// so OmaWebDeck stays 100% in sync with the Omarchy bar volume plugin.
func resolveOutputSink() string {
	initAudioBins()
	sinkMu.Lock()
	if cachedSink != "" && time.Since(cachedSinkAt) < 5*time.Second {
		s := cachedSink
		sinkMu.Unlock()
		return s
	}
	sinkMu.Unlock()

	sink := "@DEFAULT_SINK@"
	if omarchySinkPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		out, err := exec.CommandContext(ctx, omarchySinkPath).Output()
		cancel()
		if err == nil {
			if s := strings.TrimSpace(string(out)); s != "" {
				sink = s
			}
		}
	}

	sinkMu.Lock()
	cachedSink = sink
	cachedSinkAt = time.Now()
	sinkMu.Unlock()
	return sink
}

func ReadAudioState() AudioState {
	initAudioBins()
	if pactlPath != "" {
		sink := resolveOutputSink()
		var (
			vol, micVol       int
			muted, micMuted   bool
			ok                bool
			wg                sync.WaitGroup
		)
		wg.Add(2)
		go func() { defer wg.Done(); vol, muted, ok = readPactlSink(sink) }()
		go func() {
			defer wg.Done()
			if wpctlPath != "" {
				micVol, micMuted, _ = readWpctlNode("@DEFAULT_AUDIO_SOURCE@")
			}
		}()
		wg.Wait()
		if ok {
			return AudioState{
				Available: true,
				Volume:    vol,
				Muted:     muted,
				MicVolume: micVol,
				MicMuted:  micMuted,
			}
		}
	}

	if wpctlPath == "" {
		return AudioState{}
	}
	var (
		vol, micVol     int
		muted, micMuted bool
		ok              bool
		wg              sync.WaitGroup
	)
	wg.Add(2)
	go func() { defer wg.Done(); vol, muted, ok = readWpctlNode("@DEFAULT_AUDIO_SINK@") }()
	go func() { defer wg.Done(); micVol, micMuted, _ = readWpctlNode("@DEFAULT_AUDIO_SOURCE@") }()
	wg.Wait()
	if !ok {
		return AudioState{}
	}
	return AudioState{
		Available: true,
		Volume:    vol,
		Muted:     muted,
		MicVolume: micVol,
		MicMuted:  micMuted,
	}
}

func readPactlSink(sink string) (int, bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	var (
		volOut, muteOut []byte
		volErr          error
		wg              sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		volCmd := exec.CommandContext(ctx, pactlPath, "get-sink-volume", sink)
		volCmd.Env = append(volCmd.Environ(), "LC_ALL=C")
		volOut, volErr = volCmd.Output()
	}()
	go func() {
		defer wg.Done()
		muteCmd := exec.CommandContext(ctx, pactlPath, "get-sink-mute", sink)
		muteCmd.Env = append(muteCmd.Environ(), "LC_ALL=C")
		muteOut, _ = muteCmd.Output()
	}()
	wg.Wait()

	if volErr != nil {
		return 0, false, false
	}
	m := rePactlPct.FindStringSubmatch(string(volOut))
	if len(m) < 2 {
		return 0, false, false
	}
	pct, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false, false
	}
	if pct > 100 {
		pct = 100
	}
	muted := strings.Contains(strings.ToLower(string(muteOut)), "yes")
	return pct, muted, true
}

func readWpctlNode(node string) (int, bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, wpctlPath, "get-volume", node).Output()
	if err != nil {
		return 0, false, false
	}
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
	pct := int(f*100 + 0.5)
	if pct > 100 {
		pct = 100
	}
	return pct, muted, true
}

func SetVolume(node string, pct int) error {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	if node == "@DEFAULT_AUDIO_SINK@" {
		if _, err := exec.LookPath("pactl"); err == nil {
			sink := resolveOutputSink()
			return exec.CommandContext(ctx, "pactl", "set-sink-volume", sink, fmt.Sprintf("%d%%", pct)).Run()
		}
	}
	return exec.CommandContext(ctx, "wpctl", "set-volume", node, fmt.Sprintf("%d%%", pct)).Run()
}

func ToggleMute(node string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	if node == "@DEFAULT_AUDIO_SINK@" {
		if _, err := exec.LookPath("omarchy-audio-output-volume"); err == nil {
			return exec.CommandContext(ctx, "omarchy-audio-output-volume", "mute-toggle").Run()
		}
		if _, err := exec.LookPath("pactl"); err == nil {
			sink := resolveOutputSink()
			return exec.CommandContext(ctx, "pactl", "set-sink-mute", sink, "toggle").Run()
		}
	}
	return exec.CommandContext(ctx, "wpctl", "set-mute", node, "toggle").Run()
}
