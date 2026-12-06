---
name: omawebdeck
description: |
  Configure, organize, customize, and troubleshoot OmaWebDeck — a local Omarchy/Hyprland
  shortcut deck, hardware telemetry dashboard, and Safari iOS WebRTC webcam server.
  Use when the user asks to add, edit, reorganize, or design OmaWebDeck pages, buttons,
  macros, themes, OLED settings, or troubleshoot the iPhone connection or v4l2loopback webcam.
license: MIT
metadata:
  version: "0.1.0"
---

# OmaWebDeck Agent Skill

OmaWebDeck turns an old iPhone (or any browser) into a local Omarchy/Hyprland desk console + WebRTC webcam (`/dev/video10`).

## Key Paths & Commands

- **Config file:** `~/.config/omawebdeck/config.toml`
- **Source repo:** `~/Code/omawebdeck`
- **Systemd user service:** `systemctl --user status|restart omawebdeck.service`
- **Inspect live status (JSON):** `omawebdeck status` (or `curl -s http://127.0.0.1:8442/api/info`)
- **Hot-reload after editing `config.toml`:** `omawebdeck reload` (reloads from disk and pushes immediately to all connected phones via WebSocket without dropping an active webcam stream!)
- **Live HTTP API (local):**
  - `GET http://127.0.0.1:8442/api/info` — URLs, detected IPs, Omarchy theme, webcam/v4l2 status
  - `GET http://127.0.0.1:8442/api/config` — full current configuration as JSON
  - `PUT http://127.0.0.1:8442/api/config` — validate, save to `config.toml`, and push live
  - `POST http://127.0.0.1:8442/api/config/reload` — reload `config.toml` from disk and push live
  - `POST http://127.0.0.1:8442/api/theme/reload` — re-read Omarchy's active theme immediately

## Standard Workflow for Organizing the Deck

1. **Read current state:** Run `omawebdeck status` and read `~/.config/omawebdeck/config.toml`.
2. **Edit `~/.config/omawebdeck/config.toml`** directly (preserving `[server]`, `[theme]`, `[webcam]` unless the user asked to change them).
3. **Validate & push live:** Run `omawebdeck reload`. If TOML syntax is invalid, it prints the parse error and leaves the running config intact.
4. **Confirm with the user** what pages/buttons were added or reorganized.

## `config.toml` Schema Reference

### `[theme]`
- `mode`: `"auto"` (follows Omarchy `~/.local/state/omarchy/current/theme/colors.toml` automatically), `"omarchy"`, or a built-in preset slug: `"kanagawa"`, `"tokyo-night"`, `"catppuccin"`, `"gruvbox"`, `"nord"`, `"rose-pine"`, `"everforest"`, `"oled-pure"`.
- `fallback`: preset slug used when Omarchy is not detected.
- `oled_black`: `true`/`false` — forces pure `#000000` background to protect OLED screens.
- `font_family`: monospace font name (default `"JetBrains Mono"`).

### `[[dashboards]]` and `[[dashboards.widgets]]`
Create any number of separate Dashboards (tabs inside the `DASH` view):
- `id`: unique slug (e.g. `"home"`, `"sys"`, `"obs"`)
- `title`: short uppercase tab label (e.g. `"HOME"`, `"SYS"`, `"OBS"`)
- `columns`: grid column count (`2`, `3`, `4`)
- `[[dashboards.widgets]]`:
  - `type`: `"cpu"`, `"ram"`, `"net"`, `"gpu"`, `"procs"`, `"media"`, `"host"`, `"obs_controls"`, `"obs_scenes"`, `"deck_quick"` (embeds quick buttons + vertical volume fader)
  - `title`: optional custom card title
  - `deck_id`: (for `deck_quick`) which `[[pages]]` ID to embed
  - `span`: optional column span (`1`, `2`)
  - `rows`: optional row span (`1`, `2`)

### `[[pages]]` and `[[pages.buttons]]`
Each page has:
- `id`: unique slug (e.g. `"main"`, `"omarchy"`, `"dev"`, `"media"`)
- `title`: short uppercase tab label (e.g. `"DECK"`, `"OMARCHY"`, `"DEV"`)
- `columns`: `2`, `3`, `4`, or `6` (use `4` for landscape iPhone, `3` for larger tiles)

Each button inside `[[pages.buttons]]` has:
- `id`: unique string ID (e.g. `"term"`, `"ws1"`, `"obs-rec"`). **Must be unique across all pages.**
- `label`: short uppercase title (1–2 words, e.g. `"TERMINAL"`, `"MIC MUTE"`).
- `sub`: optional short subtitle (e.g. `"Super+Return"`, `"PipeWire"`, `"Hyprland"`).
- `icon`: one of `terminal`, `globe`, `search`, `lock`, `grid`, `camera`, `mic`, `volume`, `maximize`, `palette`, `image`, `moon`, `coffee`, `layers`, `x`.
- `color`: one of `accent`, `blue`, `cyan`, `green`, `yellow`, `orange`, `red`, `magenta`.
- `span`: optional column span (`1`, `2`, `3`; default `1`).
- `kind`:
  - `"workspace"` — switches Hyprland workspace (`command = "1"`, `"2"`, etc.)
  - `"hyprctl"` — executes `hyprctl <command>` (e.g. `"dispatch togglefloating"`, `"dispatch fullscreen 1"`, `"dispatch killactive"`)
  - `"audio"` — PipeWire `wpctl` action: `"toggle-sink"`, `"toggle-mic"`, `"vol-up"`, `"vol-down"`
  - `"media"` — MPRIS media action via D-Bus: `"play-pause"`, `"next"`, `"prev"`
  - `"shell"` — runs `sh -c "<command>"` asynchronously (e.g. `"omarchy-toggle-nightlight"`, `"omarchy capture screenshot region copy"`, `"omarchy-system-lock"`)

## Layout Design Guidelines

- Group buttons by workflow into clean pages (e.g., `DECK`, `OMARCHY`, `DEV`, `MEDIA`) instead of cramming 20+ tiny buttons onto one page.
- Aim for **8–12 buttons per page** on a 4-column landscape grid so every tile is comfortable to tap on an iPhone screen.
- Use consistent color semantics: `red` for destructive/mute/record, `yellow`/`orange` for toggles/lock/capture, `blue`/`cyan` for navigation/workspaces, `green` for launch/start, `magenta` for Omarchy themes/visuals.
- Always use unique `id` values; duplicate IDs cause only the first matching button to execute.

## Troubleshooting

- **Phone cannot load URL:** Check `sudo ufw status` (ports `8442/tcp`, `8443/tcp`, `8444/udp` must allow the phone's subnet — LAN `192.168.0.0/16` or Tailscale `100.64.0.0/10`), and confirm iOS **Settings → Privacy & Security → Local Network** allows Safari.
- **Safari camera blocked:** Must use HTTPS (`:8443`) after installing `/ca.crt` via `http://<ip>:8442/ca-setup` and enabling full trust in iOS **Settings → General → About → Certificate Trust Settings**.
- **Virtual camera missing:** Check `v4l2-ctl --list-devices` and `lsmod | grep v4l2loopback`. Reload with `sudo modprobe v4l2loopback devices=1 video_nr=10 card_label="OmaWebDeck Cam" exclusive_caps=1`.
