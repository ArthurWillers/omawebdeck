package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type MediaState struct {
	Available bool   `json:"available"`
	Player    string `json:"player,omitempty"`
	Status    string `json:"status,omitempty"` // Playing, Paused, Stopped
	Title     string `json:"title,omitempty"`
	Artist    string `json:"artist,omitempty"`
	ArtID     string `json:"art_id,omitempty"`
}

var (
	reStatus = regexp.MustCompile(`^s\s+"([^"]+)"`)
	reTitle  = regexp.MustCompile(`"xesam:title"\s+s\s+"([^"]*)"`)
	reArtist = regexp.MustCompile(`"xesam:artist"\s+as\s+\d+\s+"([^"]*)"`)
	reArtURL = regexp.MustCompile(`"mpris:artUrl"\s+s\s+"([^"]*)"`)

	artMu    sync.Mutex
	artCache = make(map[string]string) // sha256 -> artUrl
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
		if m := reArtURL.FindStringSubmatch(raw); len(m) == 2 && m[1] != "" {
			sum := sha256.Sum256([]byte(m[1]))
			id := hex.EncodeToString(sum[:8])
			artMu.Lock()
			if len(artCache) > 32 {
				artCache = make(map[string]string)
			}
			artCache[id] = m[1]
			artMu.Unlock()
			st.ArtID = id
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

// ReadMediaArt safely fetches cached MPRIS album art by opaque hash ID without exposing local file paths.
func ReadMediaArt(id string) ([]byte, string, bool) {
	artMu.Lock()
	rawURL, ok := artCache[id]
	artMu.Unlock()
	if !ok || rawURL == "" {
		return nil, "", false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", false
	}
	const maxArt = 2 * 1024 * 1024
	if u.Scheme == "file" {
		clean := filepath.Clean(u.Path)
		home, _ := os.UserHomeDir()
		if !strings.HasPrefix(clean, filepath.Join(home, ".cache")) && !strings.HasPrefix(clean, "/tmp") {
			return nil, "", false
		}
		f, err := os.Open(clean)
		if err != nil {
			return nil, "", false
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxArt))
		if err != nil || len(data) == 0 {
			return nil, "", false
		}
		return data, http.DetectContentType(data), true
	}
	if u.Scheme == "https" || u.Scheme == "http" {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get(rawURL)
		if err != nil {
			return nil, "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, "", false
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxArt))
		if err != nil || len(data) == 0 {
			return nil, "", false
		}
		return data, http.DetectContentType(data), true
	}
	return nil, "", false
}
