# OmaWebDeck

Turn an old iPhone (or any phone with a browser) into a **100% local, zero-app-install shortcut deck, system telemetry panel, and WebRTC webcam** — designed for **Omarchy + Hyprland + PipeWire** and **Safari iOS PWA**.

Licensed under **MIT**. Single static Go binary with embedded web UI, pure-Go local Root CA for Safari HTTPS, device-token authentication, and native WebRTC H.264 ingest via `pion/webrtc`.

---

## Features

- **100% Browser-Based (Safari iOS PWA):** No App Store app needed. Add to Home Screen in Safari for a full-screen, safe-area-aware, Wake-Lock-enabled desk console.
- **Omarchy Auto-Theme Sync:** Automatically detects Omarchy (`~/.local/state/omarchy/current/theme/colors.toml`) and pushes palette changes live to your phone via WebSocket — zero reload needed.
- **Built-in Omarchy Presets + OLED Pure Black:** Works on any Linux/desktop with built-in palettes (`kanagawa`, `tokyo-night`, `catppuccin`, `gruvbox`, `nord`, `rose-pine`, `everforest`, `oled-pure`) plus an **OLED Blackout** cover to prevent screen burn-in while streaming.
- **Hyprland & PipeWire Native:** Live workspace switcher, active window title, CPU/RAM/Temp/Battery telemetry, PipeWire sink/mic volume & mute (`wpctl`), MPRIS media controls, and customizable shortcut pages (`config.toml` + desktop `/setup` live editor).
- **OBS Studio & Discord Voice Widgets:** Built-in dashboard widgets for `obs-websocket` (`obs_controls`, `obs_scenes`) and Discord local RPC voice status & mute/deaf toggles.
- **Safari H.264 Webcam → Linux `v4l2loopback` / P2P OBS Receiver:** Streams your iPhone's rear lenses (`0.5x` / `1x` / `2x`) directly over LAN to `/dev/videoX` or directly into OBS Browser Source (`/cam-receiver`).
- **Local Device Pairing & CA Security:** Per-device 256-bit bearer tokens (`devices.json` `0600`), Bluetooth-style 6-digit desktop approval, one-time recovery code (`OWD1-...`), CA SHA-256 fingerprint verification, and `omawebdeck rotate-ca`. See [SECURITY.md](SECURITY.md) for the full threat model.

---

## Interactive Demo

Try the UI directly in your browser on **GitHub Pages** (`docs/`):
- **Landing & Phone Frame:** `https://arthurwillers.github.io/omawebdeck/`
- **Simulated Data:** The demo uses the exact same embedded frontend (`app.js` + `styles.css`) backed by `docs/demo-mock.js` (simulated telemetry, OBS Studio, Discord voice, MPRIS media, and context rules — no pairing or desktop server required).

---

## Widgets, Visual Editor & Context Rules

- **Widgets:** `summary` (1-line status), `cpu` (sparkline + double-tap hardware details modal), `ram`, `net`, `gpu`, `procs`, `disks`, `host`, `clock`, `pomodoro` (focus ring timer), `phone_battery`, `media`, `deck_quick`, `obs_controls`, `obs_scenes`, and `discord_voice`.
- **Visual Layout Editor (`/setup`):** 12×6 drag-and-drop / resize grid, searchable widget catalog, page templates (`Streaming`, `Meeting`, `Focus`, `Night`), landscape/portrait preview, explicit dirty-state `Save` / `Revert` (`Ctrl+S`), and live WebSocket push.
- **Context Rules & AOD:** Local triggers (`obs_live`, `media_playing`, `night`) propose page switches with a polite **3-second countdown** (`Stay` / `Go now` / `Dismiss`) and `Pause rules 1h`. Always-On Display (**AOD**) shows time, date, and battery on pure black with an explicit **Exit AOD** button.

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
On first run in a terminal, OmaWebDeck displays a **one-time recovery code** (`OWD1-...`) and asks you to confirm it, plus an ephemeral **Pairing Token** in stdout.

### 2. Pair Your iPhone (First Time)
1. Scan or open `http://<your-ip>:8442/ca-setup` in iPhone Safari.
2. Verify the **CA SHA-256 Fingerprint** against your desktop terminal, then tap **Install Local CA Certificate** → Allow.
3. On iPhone: **Settings → Profile Downloaded → Install**.
4. On iPhone: **Settings → General → About → Certificate Trust Settings** → enable **OmaWebDeck Local CA**.
5. Open `https://<your-ip>:8443/setup` (or `https://<your-ip>:8443`), enter the **Pairing Token** from your desktop terminal, and tap **Share → Add to Home Screen**.

> **Lost all paired devices?** Pair a new device using your `OWD1-...` recovery code, or delete `~/.config/omawebdeck/devices.json` on the desktop and restart `omawebdeck`.
>
> **Rotate Local CA:** Run `omawebdeck rotate-ca` (backs up the old CA with `0600`), restart the service, and reinstall the new CA on your phones via `/ca-setup`.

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

## OBS Studio Integration (`obs_controls` & `obs_scenes`)

OmaWebDeck connects directly to **OBS Studio** via `obs-websocket` (default port `4455`):

1. In OBS Studio: **Tools → WebSocket Server Settings → Enable WebSocket server**.
2. OmaWebDeck reads the WebSocket port and password directly from `~/.config/obs-studio/plugin_config/obs-websocket/config.json` into memory only (never stored in OmaWebDeck's config).
3. Add `obs_controls` and `obs_scenes` widgets to a `[[dashboards]]` entry in `config.toml` (or via `/setup`):
   - **`obs_controls`:** Launch/Stop OBS (tracks only the PID launched by OmaWebDeck), toggle **Virtual Cam**, **Record** (+ Pause/Resume), **Stream**, **Replay Buffer** (+ Save Replay), **Studio Mode** + **Transition**, and per-input **Audio Mute**.
   - **`obs_scenes`:** Switch active Program scene (or Preview scene when Studio Mode is enabled).

---

## Discord Voice Widget

OmaWebDeck integrates with the local **Discord Desktop RPC** socket to display voice channel participants (with live speaking/mute/deaf indicators) and toggle self-mute / self-deaf:

1. Create an application in the [Discord Developer Portal](https://discord.com/developers/applications) and add `http://127.0.0.1` as an OAuth2 Redirect URI.
2. Add your credentials to `~/.config/omawebdeck/config.toml` (written with `0600` permissions; `client_secret` is never returned by `GET /api/config` or WebSockets):
   ```toml
   [discord]
   enabled = true
   client_id = "YOUR_CLIENT_ID"
   client_secret = "YOUR_CLIENT_SECRET"
   ```
3. Reload with `omawebdeck reload`. On first connect, approve the local Discord RPC authorization prompt on your desktop.

---

## Configuration & Security

Default config lives at `~/.config/omawebdeck/config.toml` (`0600`) and is backed up automatically (up to 3 slots) on every save.

- **Network bind:** `[server] host = "0.0.0.0"` exposes the deck on all active interfaces (LAN + Tailscale). Set `host = "127.0.0.1"` to restrict to local loopback only.
- **Shell buttons:** `allow_shell_exec = false` disables `kind = "shell"` buttons (recommended on shared/untrusted networks). Non-desktop API clients cannot create or modify `shell`/`hyprctl` buttons.
- **Supported button `kind` values:** `workspace`, `hyprctl`, `audio`, `media`, `shell`.
- **Dependencies:** `go.mod` pins all dependencies; new dependencies require manual review before adding.

---

## License

MIT — see [LICENSE](LICENSE).
