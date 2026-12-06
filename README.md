# OmaWebDeck

Turn an old iPhone (or any phone with a browser) into a **100% local, zero-app-install shortcut deck, system telemetry panel, and WebRTC webcam** — designed for **Omarchy + Hyprland + PipeWire** and **Safari iOS PWA**.

Licensed under **MIT**. Single static Go binary with embedded web UI, pure-Go local Root CA for Safari HTTPS, and native WebRTC H.264 ingest via `pion/webrtc`.

---

## Features

- **100% Browser-Based (Safari iOS PWA):** No App Store app needed. Add to Home Screen in Safari for a full-screen, safe-area-aware, Wake-Lock-enabled desk console.
- **Omarchy Auto-Theme Sync:** Automatically detects Omarchy (`~/.local/state/omarchy/current/theme/colors.toml`) and pushes palette changes live to your phone via WebSocket — zero reload needed.
- **Built-in Omarchy Presets + OLED Pure Black:** Works on any Linux/desktop with built-in palettes (`kanagawa`, `tokyo-night`, `catppuccin`, `gruvbox`, `nord`, `rose-pine`, `everforest`, `oled-pure`) plus an **OLED Blackout** cover to prevent screen burn-in while streaming.
- **Hyprland & PipeWire Native:** Live workspace switcher, active window title, CPU/RAM/Temp/Battery telemetry, PipeWire sink/mic volume & mute (`wpctl`), and customizable shortcut pages (`config.toml` + desktop `/setup` live editor).
- **Safari H.264 Webcam → Linux `v4l2loopback`:** Streams your iPhone's hardware-encoded H.264 rear lenses (`0.5x` / `1x` / `2x`) directly over LAN to `/dev/videoX` via `ffmpeg`, usable in Meet, Zoom, Discord, and OBS.
- **One-Tap iOS HTTPS Setup:** Built-in local Root CA (valid for LAN IPs + Tailscale + localhost) with an HTTP helper page and QR codes on `/setup`.

---

## Quick Start

### 1. Build & Run
```bash
make build
./omawebdeck
```
Or install to `~/.local/bin/omawebdeck`:
```bash
make install
omawebdeck
```

### 2. Pair Your iPhone (First Time)
Open `https://<your-ip>:8443/setup` on your desktop (or scan the URL printed in the terminal):
1. Scan the **HTTP CA Setup QR** (`http://<your-ip>:8442`) with your iPhone Camera.
2. Tap **Install Local CA Certificate** → Allow.
3. On iPhone: **Settings → Profile Downloaded → Install**.
4. On iPhone: **Settings → General → About → Certificate Trust Settings** → enable **OmaWebDeck Local CA**.
5. Open `https://<your-ip>:8443` in Safari and tap **Share → Add to Home Screen**.

### 3. Enable Linux Virtual Webcam (`v4l2loopback`)
On Arch / Omarchy:
```bash
sudo pacman -S v4l2loopback-dkms linux-headers
sudo modprobe v4l2loopback devices=1 video_nr=10 card_label="OmaWebDeck Cam" exclusive_caps=1
```
To persist across reboots:
```bash
echo "v4l2loopback" | sudo tee /etc/modules-load.d/v4l2loopback.conf
echo 'options v4l2loopback devices=1 video_nr=10 card_label="OmaWebDeck Cam" exclusive_caps=1' | sudo tee /etc/modprobe.d/v4l2loopback.conf
```

### 4. Optional: Omarchy Instant Theme Hook & Systemd Service
OmaWebDeck already polls Omarchy's theme state every second automatically, and you can also install the push hook:
```bash
omawebdeck install-omarchy
```
Run automatically at login:
```bash
install -Dm644 contrib/systemd/omawebdeck.service ~/.config/systemd/user/omawebdeck.service
systemctl --user enable --now omawebdeck.service
```

---

## Configuration

Default config is created at `~/.config/omawebdeck/config.toml` and can be edited directly or via `https://<your-ip>:8443/setup` (changes push live to connected phones).

Supported button `kind` values:
- `workspace` — switches Hyprland workspace (`command = "1"`)
- `hyprctl` — runs `hyprctl <command>` (e.g. `dispatch togglefloating`)
- `audio` — PipeWire actions (`toggle-sink`, `toggle-mic`, `vol-up`, `vol-down`)
- `shell` — launches a shell command asynchronously (can be disabled via `allow_shell_exec = false`)

---

## License

MIT — see [LICENSE](LICENSE).
