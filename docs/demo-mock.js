(() => {
  window.OMAWEBDECK_DEMO = true;
  // Interactive client-side simulation for the OmaWebDeck static demo (GitHub Pages).
  const PRESETS = {
    kanagawa: {
      name: "kanagawa", source: "demo", mode: "dark",
      accent: "#7e9cd8", selection: "#363646", muted: "#54546D",
      background: "#1f1f28", dark_background: "#17171e", darker_background: "#111116", lighter_background: "#223249",
      foreground: "#dcd7ba", dark_foreground: "#727169", light_foreground: "#c8c093",
      red: "#c34043", yellow: "#c0a36e", orange: "#c17158", green: "#76946a", cyan: "#6a9589", blue: "#7e9cd8", magenta: "#957fb8",
      font_family: "JetBrains Mono",
    },
    "tokyo-night": {
      name: "tokyo-night", source: "demo", mode: "dark",
      accent: "#7aa2f7", selection: "#33467c", muted: "#565f89",
      background: "#1a1b26", dark_background: "#16161e", darker_background: "#101014", lighter_background: "#24283b",
      foreground: "#c0caf5", dark_foreground: "#565f89", light_foreground: "#a9b1d6",
      red: "#f7768e", yellow: "#e0af68", orange: "#ff9e64", green: "#9ece6a", cyan: "#7dcfff", blue: "#7aa2f7", magenta: "#bb9af7",
      font_family: "JetBrains Mono",
    },
    catppuccin: {
      name: "catppuccin", source: "demo", mode: "dark",
      accent: "#89b4fa", selection: "#45475a", muted: "#6c7086",
      background: "#1e1e2e", dark_background: "#181825", darker_background: "#11111b", lighter_background: "#313244",
      foreground: "#cdd6f4", dark_foreground: "#6c7086", light_foreground: "#bac2de",
      red: "#f38ba8", yellow: "#f9e2af", orange: "#fab387", green: "#a6e3a1", cyan: "#94e2d5", blue: "#89b4fa", magenta: "#cba6f7",
      font_family: "JetBrains Mono",
    },
    gruvbox: {
      name: "gruvbox", source: "demo", mode: "dark",
      accent: "#fabd2f", selection: "#504945", muted: "#7c6f64",
      background: "#282828", dark_background: "#1d2021", darker_background: "#141617", lighter_background: "#3c3836",
      foreground: "#ebdbb2", dark_foreground: "#928374", light_foreground: "#d5c4a1",
      red: "#fb4934", yellow: "#fabd2f", orange: "#fe8019", green: "#b8bb26", cyan: "#8ec07c", blue: "#83a598", magenta: "#d3869b",
      font_family: "JetBrains Mono",
    },
    nord: {
      name: "nord", source: "demo", mode: "dark",
      accent: "#88c0d0", selection: "#434c5e", muted: "#616e88",
      background: "#2e3440", dark_background: "#242933", darker_background: "#1b1f27", lighter_background: "#3b4252",
      foreground: "#eceff4", dark_foreground: "#616e88", light_foreground: "#d8dee9",
      red: "#bf616a", yellow: "#ebcb8b", orange: "#d08770", green: "#a3be8c", cyan: "#88c0d0", blue: "#81a1c1", magenta: "#b48ead",
      font_family: "JetBrains Mono",
    },
    "oled-pure": {
      name: "oled-pure", source: "demo", mode: "dark",
      accent: "#7aa2f7", selection: "#22222a", muted: "#565f89",
      background: "#000000", dark_background: "#000000", darker_background: "#000000", lighter_background: "#0c0c0e",
      foreground: "#e2e4ec", dark_foreground: "#666b80", light_foreground: "#b8bdd0",
      red: "#f7768e", yellow: "#e0af68", orange: "#ff9e64", green: "#9ece6a", cyan: "#7dcfff", blue: "#7aa2f7", magenta: "#bb9af7",
      font_family: "JetBrains Mono",
    },
  };

  function getPalette(mode, oled) {
    const base = Object.assign({}, PRESETS[mode] || PRESETS.kanagawa);
    if (oled) {
      base.background = "#000000";
      base.dark_background = "#000000";
      base.darker_background = "#000000";
      base.lighter_background = "#0c0c0e";
    }
    return base;
  }

  const demoConfig = {
    theme: { mode: "kanagawa", oled_black: false, font_family: "JetBrains Mono" },
    dashboards: [
      {
        id: "home", title: "HOME", columns: 12, rows: 6,
        widgets: [
          { type: "cpu", x: 1, y: 1, w: 3, h: 3 },
          { type: "ram", x: 4, y: 1, w: 3, h: 3 },
          { type: "net", x: 1, y: 4, w: 3, h: 3 },
          { type: "media", x: 4, y: 4, w: 3, h: 3 },
          { type: "deck_quick", deck_id: "deck", x: 7, y: 1, w: 6, h: 6 },
        ],
      },
      {
        id: "streaming", title: "STREAMING", columns: 12, rows: 6,
        widgets: [
          { type: "summary", x: 1, y: 1, w: 12, h: 1 },
          { type: "obs_controls", x: 1, y: 2, w: 5, h: 5 },
          { type: "obs_scenes", x: 6, y: 2, w: 4, h: 3 },
          { type: "discord_voice", x: 10, y: 2, w: 3, h: 3 },
          { type: "media", x: 6, y: 5, w: 7, h: 2 },
        ],
      },
      {
        id: "meeting", title: "MEETING", columns: 12, rows: 6,
        widgets: [
          { type: "summary", x: 1, y: 1, w: 12, h: 1 },
          { type: "discord_voice", x: 1, y: 2, w: 6, h: 3 },
          { type: "deck_quick", deck_id: "deck", x: 7, y: 2, w: 6, h: 5 },
          { type: "clock", x: 1, y: 5, w: 6, h: 2 },
        ],
      },
      {
        id: "focus", title: "FOCUS", columns: 12, rows: 6,
        widgets: [
          { type: "pomodoro", x: 1, y: 1, w: 6, h: 4 },
          { type: "media", x: 7, y: 1, w: 6, h: 4 },
          { type: "clock", x: 1, y: 5, w: 6, h: 2 },
          { type: "cpu", x: 7, y: 5, w: 6, h: 2 },
        ],
      },
      {
        id: "night", title: "NIGHT", columns: 12, rows: 6,
        widgets: [
          { type: "clock", x: 1, y: 1, w: 8, h: 4 },
          { type: "phone_battery", x: 9, y: 1, w: 4, h: 4 },
          { type: "summary", x: 1, y: 5, w: 12, h: 2 },
        ],
      },
      {
        id: "sys", title: "SYS", columns: 3,
        widgets: [
          { type: "cpu" }, { type: "ram" }, { type: "net" },
          { type: "disks" }, { type: "procs" }, { type: "host" },
        ],
      },
    ],
    rules: [
      { id: "obs-live", name: "OBS Live", trigger: "obs_live", target_type: "dashboard", target_id: "streaming", enabled: true, priority: 10 },
    ],
    pages: [
      {
        id: "deck", title: "DECK", columns: 3,
        buttons: [
          { id: "lock", label: "LOCK", sub: "Hold: Standby", icon: "lock", color: "yellow", kind: "shell", command: "lock" },
          { id: "nightlight", label: "NIGHTLIGHT", sub: "Omarchy", icon: "moon", color: "orange", kind: "shell", command: "nightlight" },
          { id: "idle", label: "IDLE LOCK", sub: "Omarchy", icon: "coffee", color: "green", kind: "shell", command: "idle" },
          { id: "float", label: "FLOAT WIN", sub: "Hyprland", icon: "layers", color: "blue", kind: "hyprctl", command: "togglefloating" },
          { id: "full", label: "FULLSCREEN", sub: "Hyprland", icon: "maximize", color: "accent", kind: "hyprctl", command: "fullscreen" },
          { id: "close", label: "CLOSE WIN", sub: "Hyprland", icon: "x", color: "red", kind: "hyprctl", command: "killactive" },
        ],
      },
      {
        id: "media", title: "MEDIA", columns: 3,
        buttons: [
          { id: "prev", label: "PREV", sub: "MPRIS", icon: "prev", color: "blue", kind: "media", command: "prev" },
          { id: "play", label: "PLAY/PAUSE", sub: "MPRIS", icon: "play", color: "green", kind: "media", command: "play-pause" },
          { id: "next", label: "NEXT", sub: "MPRIS", icon: "next", color: "blue", kind: "media", command: "next" },
          { id: "mute", label: "MUTE AUDIO", sub: "PipeWire", icon: "volume", color: "red", kind: "audio", command: "toggle-sink" },
          { id: "mic", label: "MUTE MIC", sub: "PipeWire", icon: "mic", color: "orange", kind: "audio", command: "toggle-mic" },
          { id: "vup", label: "VOL +", sub: "Hold to repeat", icon: "volume", color: "cyan", kind: "audio", command: "vol-up", repeat: true },
        ],
      },
    ],
  };

  let cpuVal = 24.5;
  let ramVal = 48.2;
  const hist = [];
  for (let i = 0; i < 24; i++) {
    hist.push({
      cpu: 18 + Math.sin(i * 0.4) * 10 + Math.random() * 5,
      ram: 46 + Math.cos(i * 0.2) * 3,
      net_rx: 120 + Math.random() * 400,
      net_tx: 40 + Math.random() * 120,
    });
  }

  const state = {
    activeWS: 1,
    audio: { available: true, volume: 68, muted: false, mic_volume: 82, mic_muted: false },
    media: { available: true, player: "spotify", status: "Playing", title: "Midnight City (Demo)", artist: "M83" },
    obs: {
      process_running: true, connected: true, ws_enabled: true,
      current_scene: "Main Camera", preview_scene: "Screen + Cam", studio_mode: true,
      scenes: ["Main Camera", "Screen + Cam", "BRB", "Starting Soon"],
      virtual_cam: true, recording: false, record_paused: false, streaming: false,
      replay_available: true, replay_active: true, fps: 60, cpu: 4.2,
      audio_inputs: [{ name: "Mic/Aux", muted: false }, { name: "Desktop Audio", muted: false }],
    },
    discord: {
      configured: true, running: true, connected: true,
      channel_id: "demo-vc", channel_name: "Dev Lounge",
      self_mute: false, self_deaf: false,
      members: [
        { id: "1", username: "arthur", nick: "Arthur", speaking: true, mute: false, deaf: false },
        { id: "2", username: "omarchy", nick: "OmarchyBot", speaking: false, mute: false, deaf: false },
        { id: "3", username: "guest", nick: "Guest", speaking: false, mute: true, deaf: false },
      ],
    },
  };

  function makeTelemetry() {
    cpuVal = Math.max(6, Math.min(92, cpuVal + (Math.random() - 0.48) * 8));
    ramVal = Math.max(30, Math.min(88, ramVal + (Math.random() - 0.5) * 1.5));
    const rx = Math.max(15, 180 + (Math.random() - 0.3) * 420);
    const tx = Math.max(8, 55 + (Math.random() - 0.4) * 140);
    hist.push({ cpu: cpuVal, ram: ramVal, net_rx: rx, net_tx: tx });
    if (hist.length > 60) hist.shift();

    return {
      os: "linux", hostname: "omarchy-demo", kernel: "6.14.2-arch1-1",
      uptime: "4h 18m", load_avg: "1.14 0.98 0.85",
      cpu_percent: cpuVal, ram_used_mb: Math.round(ramVal * 320), ram_total_mb: 32768, ram_percent: ramVal,
      disk_used_gb: 218.4, disk_total_gb: 512.0, disk_percent: 42.6,
      net_rx_kbps: rx, net_tx_kbps: tx, temp_c: 54 + Math.random() * 4,
      battery_pct: 87, battery_status: "Discharging",
      gpu: { available: true, name: "AMD Radeon RX 7800 XT", util_pct: 19 + Math.random() * 12, temp_c: 49, mem_used_mb: 2450, mem_total_mb: 16384 },
      top_procs: [
        { pid: 1420, name: "Hyprland", cpu: 6.4, mem: 1.8 },
        { pid: 2104, name: "obs", cpu: 4.2, mem: 3.1 },
        { pid: 3310, name: "omawebdeck", cpu: 0.4, mem: 0.2 },
      ],
      hyprland: {
        available: true, active_workspace: state.activeWS,
        active_title: "nvim ~/Code/omawebdeck", active_class: "kitty",
        workspaces: [1, 2, 3, 4],
        monitors: [{ name: "DP-1", focused: true, active_ws: state.activeWS, workspaces: [1, 2, 3, 4], empty_workspaces: [5] }],
      },
      audio: state.audio,
      media: state.media,
      phone_battery: { available: true, percent: 84, charging: true, source: "demo" },
      screensaver_active: false,
      history: hist,
    };
  }

  class MockWebSocket {
    constructor(url) {
      this.url = url;
      this.readyState = 0;
      setTimeout(() => {
        this.readyState = 1;
        if (this.onopen) this.onopen({});
        this._emit("init", {
          config: demoConfig,
          theme: getPalette(demoConfig.theme.mode, demoConfig.theme.oled_black),
          presets: Object.keys(PRESETS),
          omarchy_detected: true,
          telemetry: makeTelemetry(),
          webcam: { enabled: true, live: false, device: "/dev/video10", device_ready: true, ffmpeg_ready: true },
          obs: state.obs,
          discord: state.discord,
          cam_p2p: { live: false, receivers: 0 },
          clients_count: 1,
        });
        this._timer = setInterval(() => {
          if (this.readyState !== 1) return;
          state.discord.members[0].speaking = Math.random() > 0.4;
          this._emit("telemetry", makeTelemetry());
          this._emit("discord", state.discord);
        }, 1500);
      }, 80);
    }

    _emit(type, data) {
      if (this.onmessage) {
        this.onmessage({ data: JSON.stringify({ type, data }) });
      }
    }

    send(raw) {
      let cmd;
      try { cmd = JSON.parse(raw); } catch { return; }
      switch (cmd.type) {
        case "action":
          this._emit("toast", { ok: true, message: `[DEMO] ${cmd.button_id}` });
          break;
        case "workspace":
          state.activeWS = cmd.value || 1;
          this._emit("telemetry", makeTelemetry());
          break;
        case "volume":
          if (cmd.node === "mic") state.audio.mic_volume = cmd.value;
          else state.audio.volume = cmd.value;
          this._emit("audio", state.audio);
          break;
        case "toggle_mute":
          if (cmd.node === "mic") state.audio.mic_muted = !state.audio.mic_muted;
          else state.audio.muted = !state.audio.muted;
          this._emit("audio", state.audio);
          break;
        case "media":
          if (cmd.mode === "play-pause") {
            state.media.status = state.media.status === "Playing" ? "Paused" : "Playing";
          } else if (cmd.mode === "next") {
            state.media.title = "Resonance (Demo)";
            state.media.artist = "HOME";
          } else if (cmd.mode === "prev") {
            state.media.title = "Midnight City (Demo)";
            state.media.artist = "M83";
          }
          this._emit("media", state.media);
          break;
        case "obs":
          if (cmd.mode === "toggle-rec") state.obs.recording = !state.obs.recording;
          else if (cmd.mode === "toggle-stream") state.obs.streaming = !state.obs.streaming;
          else if (cmd.mode === "toggle-vcam") state.obs.virtual_cam = !state.obs.virtual_cam;
          else if (cmd.mode === "toggle-studio") state.obs.studio_mode = !state.obs.studio_mode;
          else if (cmd.mode === "transition") {
            const tmp = state.obs.current_scene;
            state.obs.current_scene = state.obs.preview_scene;
            state.obs.preview_scene = tmp;
          } else if (cmd.mode === "set-scene") state.obs.current_scene = cmd.arg;
          else if (cmd.mode === "set-preview") state.obs.preview_scene = cmd.arg;
          else if (cmd.mode === "toggle-mute") {
            const inp = state.obs.audio_inputs.find((i) => i.name === cmd.arg);
            if (inp) inp.muted = !inp.muted;
          }
          this._emit("obs", state.obs);
          break;
        case "discord":
          if (cmd.mode === "toggle-mute") state.discord.self_mute = !state.discord.self_mute;
          if (cmd.mode === "toggle-deaf") state.discord.self_deaf = !state.discord.self_deaf;
          this._emit("discord", state.discord);
          break;
        case "set_theme":
          if (cmd.mode) demoConfig.theme.mode = cmd.mode;
          if (typeof cmd.oled_black === "boolean") demoConfig.theme.oled_black = cmd.oled_black;
          this._emit("theme", getPalette(demoConfig.theme.mode, demoConfig.theme.oled_black));
          this._emit("config", demoConfig);
          break;
      }
    }

    close() {
      this.readyState = 3;
      clearInterval(this._timer);
    }
  }
  MockWebSocket.CONNECTING = 0;
  MockWebSocket.OPEN = 1;
  MockWebSocket.CLOSING = 2;
  MockWebSocket.CLOSED = 3;
  window.WebSocket = MockWebSocket;
})();
