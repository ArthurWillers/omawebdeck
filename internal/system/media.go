package system

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type MediaState struct {
	Available bool   `json:"available"`
	Player    string `json:"player,omitempty"`
	Status    string `json:"status,omitempty"` // Playing, Paused, Stopped
	Title     string `json:"title,omitempty"`
	Artist    string `json:"artist,omitempty"`
}

var (
	reStatus = regexp.MustCompile(`^s\s+"([^"]+)"`)
	reTitle  = regexp.MustCompile(`"xesam:title"\s+s\s+"([^"]*)"`)
	reArtist = regexp.MustCompile(`"xesam:artist"\s+as\s+\d+\s+"([^"]*)"`)
)

func activeMPRISBus() string {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "busctl", "--user", "list", "--no-legend", "--acquired").Output()
	if err != nil {
		return ""
	}
	var fallback string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if !strings.HasPrefix(name, "org.mpris.MediaPlayer2.") {
			continue
		}
		// Prefer Chromium/Brave/Spotify/VLC over generic players if multiple exist
		if fallback == "" {
			fallback = name
		}
		if strings.Contains(name, "spotify") || strings.Contains(name, "mpv") || strings.Contains(name, "vlc") {
			return name
		}
	}
	return fallback
}

func ReadMediaState() MediaState {
	bus := activeMPRISBus()
	if bus == "" {
		return MediaState{}
	}
	st := MediaState{
		Available: true,
		Player:    strings.TrimPrefix(bus, "org.mpris.MediaPlayer2."),
	}
	if i := strings.Index(st.Player, ".instance"); i > 0 {
		st.Player = st.Player[:i]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()

	if out, err := exec.CommandContext(ctx, "busctl", "--user", "get-property", bus,
		"/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.Player", "PlaybackStatus").Output(); err == nil {
		if m := reStatus.FindStringSubmatch(strings.TrimSpace(string(out))); len(m) == 2 {
			st.Status = m[1]
		}
	}

	if out, err := exec.CommandContext(ctx, "busctl", "--user", "get-property", bus,
		"/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.Player", "Metadata").Output(); err == nil {
		raw := string(out)
		if m := reTitle.FindStringSubmatch(raw); len(m) == 2 {
			st.Title = truncate(m[1], 40)
		}
		if m := reArtist.FindStringSubmatch(raw); len(m) == 2 {
			st.Artist = truncate(m[1], 32)
		}
	}
	return st
}

func ControlMedia(action string) error {
	bus := activeMPRISBus()
	if bus == "" {
		return nil
	}
	method := ""
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "play-pause", "play", "pause", "toggle":
		method = "PlayPause"
	case "next":
		method = "Next"
	case "prev", "previous":
		method = "Previous"
	default:
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	return exec.CommandContext(ctx, "busctl", "--user", "call", bus,
		"/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.Player", method).Run()
}
