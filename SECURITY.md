# Security Policy & Threat Model

OmaWebDeck is a local-first shortcut deck, hardware telemetry dashboard, and WebRTC webcam server designed for a single user on a trusted desktop (Omarchy + Hyprland + PipeWire) and their personal iPhone/browser on a local network.

Security is risk management, not an on/off switch. This document defines our threat model, what is mitigated, and the residual risks we explicitly accept.

## Threat Model

### In Scope (Attackers Considered)
- **Untrusted devices on the same LAN / Wi-Fi / Tailnet** (guests, coworking Wi-Fi, other tailnet peers).
- **Malicious websites** open in the desktop or phone browser attempting CSRF or cross-origin WebSocket hijacking against `localhost` or the LAN IP.
- **Unprivileged local processes** running on the desktop trying to read secrets from config/state files.

### Out of Scope (Accepted Residual Risks)
- **Physical access / localhost desktop processes:** anyone at the unlocked keyboard can read `~/.config/omawebdeck/` or edit `config.toml`. Same-origin requests from loopback (`127.0.0.1` / `::1`) without a token are intentionally allowed as `desktop-local` so `/setup` works seamlessly on the desktop even after phones are paired; cross-origin requests from websites (`Origin` / `Referer` mismatch) are still blocked with `403 Forbidden`, and non-loopback LAN/Tailscale requests always require a valid paired device token.
- **Root / kernel compromise:** malware running as `root` can read any file or attach to any process.
- **Compromised paired phone:** if the paired iPhone itself is compromised, its bearer token in `localStorage` is compromised until revoked via `/setup` or `devices.json`.
- **Unencrypted disk theft:** the local Root CA private key (`ca.key`) and `config.toml` are stored on disk without a passphrase so the systemd user service can start unattended. Full-disk encryption (LUKS) is assumed for physical disk theft protection.

## Protected Assets (in priority order)
1. **Arbitrary command execution on the desktop** (`shell` / `hyprctl` deck buttons).
2. **Discord OAuth `client_secret` and cached OAuth token** (`discord_token.json`).
3. **Local Root CA private key** (`certs/ca.key`), which any paired iPhone trusts for OmaWebDeck's HTTPS cert.
4. **Phone webcam WebRTC feed** (`/cam-receiver`, `/api/cam-ws`, `/api/webrtc/offer`).
5. **OBS WebSocket password** (read from OBS's own config into memory only; never stored by OmaWebDeck).

## Implemented Mitigations

- **Device Authentication & Pairing:** First-boot ephemeral 256-bit pairing token displayed only on desktop stdout (never in logs or API responses), issuing per-device 256-bit bearer tokens stored as SHA-256 hashes in `devices.json` (`0600`). Supports per-device and full revocation, token TTL (default 90 days), and WebSocket inactivity auto-lock (default 12h).
- **One-Time Recovery Code:** Base32 checksummed code (`OWD1-...`) stored hashed; if all devices and the code are lost, delete `~/.config/omawebdeck/devices.json` on the desktop.
- **HTTP Helper Isolation:** Port `8442` serves only `/ca-setup`, `/ca.crt`, and `/setup` static assets; `POST /api/pair` requires HTTPS, and all other HTTP routes `301` redirect to HTTPS.
- **CSRF & WebSocket Origin Hardening:** `CheckOrigin` validates `Origin` against the request host and discovered local IPs. Authentication is enforced before WebSocket `Upgrade` via `Authorization: Bearer` or `Sec-WebSocket-Protocol`. All state-changing endpoints require `POST`/`PUT` (no state-changing `GET`s).
- **Secrets & Permissions:** `config.toml`, `devices.json`, `cli.token`, `discord_token.json`, `audit.log`, `ca.key`, and `server.key` are written with `0600` (dirs `0700`) and audited at startup. `GET /api/config` and WebSocket broadcasts strip `discord.client_secret`.
- **Command & Subprocess Hygiene:** `RLIMIT_CORE=0` and `PR_SET_DUMPABLE=0` at startup; minimal explicit subprocess `env`; process-group timeout kills for `shell` buttons; `hyprctl` subcommand allowlist + metacharacter rejection; non-desktop API clients cannot create or modify `shell`/`hyprctl` buttons; `obs` stop tracks only the PID launched by OmaWebDeck.
- **Input Validation & DoS Limits:** `http.MaxBytesReader` on all JSON bodies, WebSocket `SetReadLimit(64 KiB)`, max 8 concurrent WS clients, per-IP HTTP rate limiting, and progressive lockout on `/api/pair`.
- **Security Headers & HSTS Decision:** Strict CSP (`script-src 'self'`), `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cross-Origin-Opener-Policy: same-origin`, and `Cache-Control: no-store` on `/api/*`. **HSTS is intentionally omitted** because OmaWebDeck uses a local Root CA and dynamic LAN IPs; pinning HSTS could lock out recovery/CA-setup if a CA expires or is rotated.
- **Audit Log:** Append-only `~/.config/omawebdeck/audit.log` (`0600`) recording actions, device IDs, and source IPs without logging secrets.

## Reporting a Vulnerability

Please open a private security advisory on GitHub or contact the repository maintainer directly before disclosing publicly.
