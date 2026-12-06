(() => {
  const MAX_HIST = 45;
  const state = {
    ws: null,
    config: null,
    theme: null,
    presets: [],
    omarchyDetected: false,
    telemetry: null,
    webcam: null,
    activePageId: null,
    wakeLock: null,
    pc: null,
    stream: null,
    camRunning: false,
    oledCover: false,
    camMode: "native", // default to 100% local v4l2loopback
    camFacing: "environment", // "environment" (back) or "user" (front)
    camMirrorH: false,
    camFlipV: false,
    camRotate: 0,
    hist: { cpu: [], ram: [], net: [] },
  };

  const ICONS = {
    terminal: ">_",
    globe: "◎",
    search: "⌕",
    lock: "⊘",
    grid: "⊞",
    camera: "◉",
    mic: "●",
    volume: "♫",
    maximize: "⤢",
    palette: "◈",
    image: "▣",
    moon: "◐",
    coffee: "♨",
    layers: "❐",
    x: "✕",
  };

  const $ = (id) => document.getElementById(id);

  if (location.protocol === "http:") {
    $("http-banner").hidden = false;
  }

  // ---- Clock & Standby ----
  function updateClock() {
    const now = new Date();
    const hh = String(now.getHours()).padStart(2, "0");
    const mm = String(now.getMinutes()).padStart(2, "0");
    $("clock").textContent = `${hh}:${mm}`;
    $("standby-time").textContent = `${hh}:${mm}`;
    $("standby-date").textContent = now.toLocaleDateString(undefined, {
      weekday: "short",
      day: "2-digit",
      month: "short",
      year: "numeric",
    });
  }
  updateClock();
  setInterval(updateClock, 2000);

  // ---- Sparklines ----
  function pushHist(arr, val) {
    arr.push(val);
    if (arr.length > MAX_HIST) arr.shift();
  }

  function renderSpark(svgId, values, colorVar, fixedMax) {
    const svg = $(svgId);
    if (!svg || values.length < 2) return;
    const maxVal = fixedMax || Math.max(10, ...values);
    const w = 200;
    const h = 44;
    const step = w / (MAX_HIST - 1);
    const offset = (MAX_HIST - values.length) * step;

    let pts = "";
    for (let i = 0; i < values.length; i++) {
      const x = (offset + i * step).toFixed(1);
      const norm = Math.min(1, Math.max(0, values[i] / maxVal));
      const y = (h - 3 - norm * (h - 6)).toFixed(1);
      pts += `${x},${y} `;
    }
    const lastX = (offset + (values.length - 1) * step).toFixed(1);
    const firstX = offset.toFixed(1);
    const area = `${firstX},${h} ${pts}${lastX},${h}`;

    svg.innerHTML = `
      <polygon points="${area}" fill="var(${colorVar})" fill-opacity="0.18"></polygon>
      <polyline points="${pts}" fill="none" stroke="var(${colorVar})" stroke-width="1.8"></polyline>
    `;
  }

  // ---- Toast ----
  let toastTimer = null;
  function showToast(msg) {
    const el = $("toast");
    el.textContent = msg;
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.hidden = true; }, 1800);
  }

  // ---- Keep Awake (Wake Lock API + iOS Safari/PWA NoSleep looping video) ----
  let noSleepActive = false;
  async function requestWakeLock() {
    const vid = $("nosleep-video");
    if (vid) {
      try {
        vid.muted = true;
        vid.playsInline = true;
        vid.loop = true;
        await vid.play();
        noSleepActive = true;
      } catch {}
    }
    if ("wakeLock" in navigator) {
      try {
        state.wakeLock = await navigator.wakeLock.request("screen");
        state.wakeLock.addEventListener("release", () => {
          state.wakeLock = null;
          updateWakeLockBadge();
        });
      } catch {}
    }
    updateWakeLockBadge();
  }

  function updateWakeLockBadge() {
    const on = noSleepActive || !!state.wakeLock;
    $("btn-wakelock").textContent = on ? "KEEP AWAKE: ON" : "KEEP AWAKE: TAP";
    $("btn-wakelock").classList.toggle("active", on);
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      requestWakeLock();
    }
  });
  ["touchstart", "click"].forEach((ev) => {
    document.addEventListener(ev, () => {
      if (!noSleepActive || !state.wakeLock) requestWakeLock();
    }, { passive: true });
  });
  updateWakeLockBadge();

  // ---- Theme Engine ----
  function applyTheme(pal) {
    if (!pal) return;
    state.theme = pal;
    const r = document.documentElement.style;
    r.setProperty("--bg", pal.background);
    r.setProperty("--bg-dark", pal.dark_background || pal.background);
    r.setProperty("--bg-darker", pal.darker_background || pal.dark_background || pal.background);
    r.setProperty("--bg-light", pal.lighter_background || pal.selection);
    r.setProperty("--fg", pal.foreground);
    r.setProperty("--fg-dim", pal.dark_foreground || pal.muted);
    r.setProperty("--fg-light", pal.light_foreground || pal.foreground);
    r.setProperty("--accent", pal.accent);
    r.setProperty("--selection", pal.selection);
    r.setProperty("--border", pal.selection || pal.muted);
    r.setProperty("--red", pal.red);
    r.setProperty("--yellow", pal.yellow);
    r.setProperty("--orange", pal.orange);
    r.setProperty("--green", pal.green);
    r.setProperty("--cyan", pal.cyan);
    r.setProperty("--blue", pal.blue);
    r.setProperty("--magenta", pal.magenta);
    if (pal.font_family) {
      r.setProperty("--font", `"${pal.font_family}", "SF Mono", ui-monospace, monospace`);
    }
    const meta = $("meta-theme-color");
    if (meta) meta.setAttribute("content", pal.darker_background || pal.background);

    $("theme-active-name").textContent = `${pal.name.toUpperCase()} (${pal.source.toUpperCase()})`;
    renderThemeGrid();
  }

  function renderThemeGrid() {
    const grid = $("theme-grid");
    if (!grid || !state.config) return;
    const mode = (state.config.theme.mode || "auto").toLowerCase();
    const oled = !!state.config.theme.oled_black;
    $("btn-oled-toggle").textContent = `OLED BLACK: ${oled ? "ON" : "OFF"}`;
    $("btn-oled-toggle").classList.toggle("active", oled);

    const items = [];
    if (state.omarchyDetected) {
      items.push({ id: "auto", label: "AUTO (OMARCHY)" });
    }
    for (const p of state.presets) {
      items.push({ id: p, label: p.toUpperCase() });
    }

    grid.innerHTML = "";
    for (const it of items) {
      const btn = document.createElement("button");
      btn.className = "theme-card" + (mode === it.id ? " active" : "");
      btn.textContent = it.label;
      btn.onclick = () => sendWS({ type: "set_theme", mode: it.id });
      grid.appendChild(btn);
    }
  }

  // ---- Deck Renderer ----
  function renderDeck() {
    if (!state.config || !state.config.pages) return;
    const pages = state.config.pages;
    if (!pages.length) return;
    if (!state.activePageId || !pages.some((p) => p.id === state.activePageId)) {
      state.activePageId = pages[0].id;
    }

    const tabs = $("page-tabs");
    tabs.innerHTML = "";
    for (const p of pages) {
      const b = document.createElement("button");
      b.className = "tab-btn" + (p.id === state.activePageId ? " active" : "");
      b.textContent = p.title || p.id.toUpperCase();
      b.onclick = () => {
        state.activePageId = p.id;
        renderDeck();
      };
      tabs.appendChild(b);
    }

    const page = pages.find((p) => p.id === state.activePageId) || pages[0];
    const grid = $("deck-grid");
    grid.style.setProperty("--cols", String(page.columns || 4));
    grid.innerHTML = "";

    for (const btn of page.buttons || []) {
      grid.appendChild(createTileButton(btn));
    }

    // Also populate HOME quick-deck with up to 9 buttons from first page
    const homeGrid = $("home-deck-grid");
    if (homeGrid) {
      homeGrid.innerHTML = "";
      const firstBtns = (pages[0] && pages[0].buttons) ? pages[0].buttons.slice(0, 9) : [];
      for (const btn of firstBtns) {
        homeGrid.appendChild(createTileButton(btn));
      }
    }
  }

  function createTileButton(btn) {
    const el = document.createElement("button");
    el.className = "tile";
    if (btn.color) {
      el.style.setProperty("--tile-color", `var(--${btn.color}, var(--accent))`);
    }
    if (btn.span && btn.span > 1) {
      el.style.gridColumn = `span ${btn.span}`;
    }
    const iconChar = ICONS[btn.icon] || "▪";
    el.innerHTML = `
      <div class="tile-top">
        <span class="tile-icon">${iconChar}</span>
        <span class="tile-sub">${escapeHTML(btn.kind || "")}</span>
      </div>
      <div>
        <div class="tile-label">${escapeHTML(btn.label)}</div>
        ${btn.sub ? `<div class="tile-sub">${escapeHTML(btn.sub)}</div>` : ""}
      </div>
    `;
    el.onclick = () => {
      el.classList.add("pressed");
      setTimeout(() => el.classList.remove("pressed"), 120);
      sendWS({ type: "action", button_id: btn.id });
    };
    return el;
  }

  // ---- Telemetry ----
  function fmtRate(kbps) {
    if (kbps >= 1024) return `${(kbps / 1024).toFixed(1)}M`;
    return `${Math.round(kbps)}K`;
  }

  function renderAudio(a) {
    const avail = !!(a && a.available);
    $("audio-bar").hidden = !avail;
    if ($("audio-bar-home")) $("audio-bar-home").hidden = !avail;
    if (!avail) return;

    const vol = Math.min(100, Math.max(0, a.volume));
    const volText = a.muted ? "MUTE" : `${vol}%`;
    const micText = a.mic_muted ? "MIC OFF" : "MIC ON";

    $("vol-val").textContent = volText;
    $("btn-mute-sink").classList.toggle("muted", !!a.muted);
    $("btn-mute-mic").classList.toggle("muted", !!a.mic_muted);
    $("btn-mute-mic").textContent = micText;

    if ($("vol-val-hm")) {
      $("vol-val-hm").textContent = volText;
      $("btn-mute-sink-hm").classList.toggle("muted", !!a.muted);
      $("btn-mute-mic-hm").classList.toggle("muted", !!a.mic_muted);
      $("btn-mute-mic-hm").textContent = micText;
    }

    if (!volDragging) {
      setFaderUI(vol);
    }
  }

  function renderMedia(m) {
    const avail = !!(m && m.available);
    const pText = avail ? `${(m.player || "MPRIS").toUpperCase()} · ${(m.status || "").toUpperCase()}` : "MPRIS";
    const tText = avail ? (m.title || "Active player") : "Nothing playing";
    const aText = avail ? (m.artist || "--") : "--";
    const btnText = (avail && m.status === "Playing") ? "⏸" : "▶";

    if ($("hm-media-player")) {
      $("hm-media-player").textContent = pText;
      $("hm-media-title").textContent = tText;
      $("hm-media-artist").textContent = aText;
      $("btn-hm-play").textContent = btnText;
    }
  }

  function renderHerdr(h) {
    const card = $("w-herdr");
    if (!h || !h.available) {
      card.hidden = true;
      return;
    }
    card.hidden = false;
    $("ov-herdr-proj").textContent = (h.project || "HERDR").toUpperCase();
    const agEl = $("ov-agents");
    agEl.innerHTML = "";
    for (const a of h.agents || []) {
      const sp = document.createElement("span");
      sp.className = "agent-pill" + (a.status === "working" ? " working" : "");
      sp.textContent = `${a.name}:${a.status}`;
      agEl.appendChild(sp);
    }
    const tdEl = $("ov-todos");
    tdEl.innerHTML = "";
    if (!(h.todos && h.todos.length)) {
      tdEl.innerHTML = `<div class="proc-row"><span class="proc-name" style="color:var(--fg-dim)">No pending to-dos</span></div>`;
      return;
    }
    for (const td of h.todos) {
      const row = document.createElement("div");
      row.className = "proc-row";
      row.innerHTML = `<span class="proc-name">• ${escapeHTML(td.text)}</span><span class="proc-mem">${escapeHTML(td.priority || "")}</span>`;
      tdEl.appendChild(row);
    }
  }

  function renderPhoneBattery(pb) {
    const el = $("m-phone-bat");
    if (!el) return;
    if (pb && pb.available) {
      el.hidden = false;
      el.textContent = `PHN ${pb.percent}%${pb.charging ? "+" : ""}`;
    } else {
      el.hidden = true;
    }
  }

  function renderOBS(o) {
    if (!o) return;
    const badge = $("obs-conn-badge");
    badge.textContent = o.connected ? "CONNECTED" : (o.process_running ? "STARTING" : "OFFLINE");
    badge.classList.toggle("muted", !o.connected);

    $("obs-fps-badge").textContent = o.connected ? `${o.fps || 0} FPS` : "-- FPS";
    $("obs-cpu-badge").textContent = o.connected ? `CPU ${o.cpu || 0}%` : "CPU --%";

    const launchBtn = $("btn-obs-launch");
    launchBtn.textContent = o.process_running ? "STOP OBS" : "START OBS (TRAY)";
    launchBtn.classList.toggle("chip-accent", !o.process_running);

    $("btn-obs-vcam").classList.toggle("on", !!o.virtual_cam);
    $("obs-vcam-sub").textContent = o.virtual_cam ? "ACTIVE" : "OFF";

    $("btn-obs-rec").classList.toggle("rec", !!o.recording);
    $("obs-rec-sub").textContent = o.recording ? (o.record_time || "REC") : "IDLE";

    $("btn-obs-pause").classList.toggle("on", !!o.record_paused);
    $("obs-pause-sub").textContent = o.record_paused ? "PAUSED" : (o.recording ? "ACTIVE" : "--");

    $("btn-obs-stream").classList.toggle("rec", !!o.streaming);
    $("obs-stream-sub").textContent = o.streaming ? (o.stream_time || "LIVE") : "OFFLINE";

    $("obs-scene-current").textContent = o.current_scene || "--";
    const obsSummary = o.recording ? "OBS REC" : (o.streaming ? "OBS LIVE" : (o.virtual_cam ? "OBS VCAM" : (o.connected ? "OBS ON" : "OBS OFF")));
    if ($("hm-obs")) $("hm-obs").textContent = obsSummary;
    if ($("st-obs")) $("st-obs").textContent = obsSummary;
    const scEl = $("obs-scenes");
    scEl.innerHTML = "";
    for (const name of o.scenes || []) {
      const b = document.createElement("button");
      b.className = "scene-btn" + (name === o.current_scene ? " active" : "");
      b.textContent = name;
      b.onclick = () => sendWS({ type: "obs", mode: "scene", arg: name });
      scEl.appendChild(b);
    }

    if (o.error) {
      $("obs-diag").textContent = `OBS: ${o.error}`;
    } else if (o.connected) {
      $("obs-diag").textContent = `OBS WebSocket connected · Scene: ${o.current_scene || "--"} · Receivers: ${state.p2pReceivers || 0}`;
    } else {
      $("obs-diag").textContent = "OBS offline. Tap START OBS (TRAY) to launch with OmaWebDeck profile + Virtual Cam.";
    }
  }

  function renderTelemetry(t) {
    if (!t) return;
    state.telemetry = t;

    // Top bar
    $("m-cpu").textContent = `CPU ${Math.round(t.cpu_percent)}%`;
    $("m-ram").textContent = `RAM ${Math.round(t.ram_percent)}%`;
    $("m-temp").textContent = t.temp_c > 0 ? `${Math.round(t.temp_c)}°C` : "--°C";

    const bat = $("m-bat");
    if (t.battery_pct >= 0) {
      bat.hidden = false;
      const chg = t.battery_status === "Charging" ? "+" : "";
      bat.textContent = `BAT ${t.battery_pct}%${chg}`;
    } else {
      bat.hidden = true;
    }

    // Sparkline history & Overview dashboard
    pushHist(state.hist.cpu, t.cpu_percent);
    pushHist(state.hist.ram, t.ram_percent);
    pushHist(state.hist.net, (t.net_rx_kbps || 0) + (t.net_tx_kbps || 0));

    $("ov-cpu").textContent = `${t.cpu_percent.toFixed(1)}%`;
    $("ov-temp").textContent = t.temp_c > 0 ? `TEMP ${t.temp_c.toFixed(1)}°C` : "TEMP --";
    $("ov-load").textContent = `LOAD ${t.load_avg || "--"}`;
    renderSpark("spark-cpu", state.hist.cpu, "--blue", 100);
    renderSpark("spark-hm-cpu", state.hist.cpu, "--blue", 100);

    $("ov-ram").textContent = `${t.ram_percent.toFixed(1)}%`;
    $("ov-ram-mb").textContent = `${(t.ram_used_mb / 1024).toFixed(1)} / ${(t.ram_total_mb / 1024).toFixed(1)} GB`;
    $("ov-disk").textContent = `DISK ${t.disk_used_gb}/${t.disk_total_gb}G (${Math.round(t.disk_percent)}%)`;
    $("ov-disk-bar").style.width = `${Math.min(100, Math.round(t.disk_percent))}%`;
    renderSpark("spark-ram", state.hist.ram, "--magenta", 100);
    renderSpark("spark-hm-ram", state.hist.ram, "--magenta", 100);

    const netRate = `↓${fmtRate(t.net_rx_kbps || 0)} ↑${fmtRate(t.net_tx_kbps || 0)}`;
    $("ov-net").textContent = netRate;
    $("ov-host").textContent = t.hostname || "--";
    $("ov-uptime").textContent = `UP ${t.uptime || "--"}`;
    renderSpark("spark-net", state.hist.net, "--cyan", 0);
    renderSpark("spark-hm-net", state.hist.net, "--cyan", 0);

    // Compact HOME stats
    if ($("hm-cpu")) {
      $("hm-cpu").textContent = `${Math.round(t.cpu_percent)}%`;
      $("hm-temp").textContent = t.temp_c > 0 ? `${Math.round(t.temp_c)}°C` : "--°C";
      $("hm-ram").textContent = `${Math.round(t.ram_percent)}%`;
      $("hm-ram-mb").textContent = `${(t.ram_used_mb / 1024).toFixed(1)}G`;
      $("hm-disk").textContent = `DSK ${Math.round(t.disk_percent)}%`;
      $("hm-net").textContent = netRate;
      $("hm-uptime").textContent = `UP ${t.uptime || "--"}`;
      $("hm-gpu").textContent = (t.gpu && t.gpu.available)
        ? (t.gpu.sleeping ? "GPU D3" : `GPU ${Math.round(t.gpu.util_pct)}%`)
        : "iGPU";
    }

    // GPU & Power
    if (t.gpu && t.gpu.available) {
      if (t.gpu.sleeping) {
        $("ov-gpu-val").textContent = "D3COLD";
        $("ov-gpu-name").textContent = t.gpu.name || "NVIDIA dGPU";
        $("ov-gpu-vram").textContent = "Sleeping";
      } else {
        $("ov-gpu-val").textContent = `${Math.round(t.gpu.util_pct)}% · ${Math.round(t.gpu.temp_c)}°C`;
        $("ov-gpu-name").textContent = t.gpu.name || "NVIDIA";
        $("ov-gpu-vram").textContent = `${t.gpu.mem_used_mb} / ${t.gpu.mem_total_mb} MB`;
      }
    } else {
      $("ov-gpu-val").textContent = "iGPU";
      $("ov-gpu-name").textContent = "Integrated";
      $("ov-gpu-vram").textContent = "Shared";
    }
    $("ov-bat").textContent = t.battery_pct >= 0 ? `${t.battery_pct}% (${t.battery_status || "AC"})` : "AC Power";
    $("ov-kernel").textContent = t.kernel || "--";

    // Top processes
    const procEl = $("ov-procs");
    procEl.innerHTML = "";
    for (const p of t.top_procs || []) {
      const row = document.createElement("div");
      row.className = "proc-row";
      row.innerHTML = `<span class="proc-name">${escapeHTML(p.name)}</span><span class="proc-cpu">${p.cpu.toFixed(1)}%</span><span class="proc-mem">${p.mem.toFixed(1)}%</span>`;
      procEl.appendChild(row);
    }

    // Standby Clock strip
    $("st-cpu").textContent = `CPU ${Math.round(t.cpu_percent)}%`;
    $("st-ram").textContent = `RAM ${Math.round(t.ram_percent)}%`;
    $("st-temp").textContent = t.temp_c > 0 ? `${Math.round(t.temp_c)}°C` : "--°C";

    // Hyprland workspaces
    const wsStrip = $("ws-strip");
    wsStrip.innerHTML = "";
    if (t.hyprland && t.hyprland.available) {
      $("st-ws").textContent = `WS ${t.hyprland.active_workspace}`;
      const list = (t.hyprland.workspaces && t.hyprland.workspaces.length)
        ? t.hyprland.workspaces
        : [t.hyprland.active_workspace];
      for (const id of list) {
        const pill = document.createElement("button");
        pill.className = "ws-pill" + (id === t.hyprland.active_workspace ? " active" : "");
        pill.textContent = String(id);
        pill.onclick = () => sendWS({ type: "workspace", value: id });
        wsStrip.appendChild(pill);
      }
      $("active-win").textContent = t.hyprland.active_title || t.hyprland.active_class || "";
    }

    // PipeWire Audio, MPRIS Media, Herdr & Phone Battery
    renderAudio(t.audio);
    renderMedia(t.media);
    renderHerdr(t.herdr);
    renderPhoneBattery(t.phone_battery);
  }

  // ---- Webcam Status & Safari WebRTC ----
  function renderWebcamStatus(st) {
    if (!st) return;
    state.webcam = st;
    const pill = $("cam-pill");
    const rxCount = state.p2pReceivers || 0;
    const isLive = !!state.camRunning;
    pill.textContent = isLive ? `CAM LIVE (${rxCount})` : "CAM OFF";
    pill.classList.toggle("live", isLive);

    const port = (state.config && state.config.server && state.config.server.http_helper_port) || 8442;
    const rxUrl = `http://127.0.0.1:${port}/cam-receiver`;

    $("cam-device-label").textContent = rxCount > 0
      ? `${rxCount} OBS/PC receiver connected`
      : `Open ${rxUrl} in OBS Browser Source`;

    let actualRes = $("cam-res").value;
    if (isLive && state.stream) {
      const tr = state.stream.getVideoTracks()[0];
      if (tr && tr.getSettings) {
        const s = tr.getSettings();
        if (s.width && s.height) {
          actualRes = `${s.width}×${s.height}${s.frameRate ? " @ " + Math.round(s.frameRate) + "fps" : ""}`;
        }
      }
    }

    const lines = [
      `MODE      : LOCAL P2P WebRTC (Safari ↔ OBS/Browser)`,
      `STATE     : ${isLive ? `LIVE · ACTUAL ${actualRes}` : "STANDBY"}`,
      `RECEIVERS : ${rxCount} connected`,
      `OBS URL   : ${rxUrl}`,
    ];
    if (location.protocol !== "https:") {
      lines.push("HTTPS     : Open /ca-setup to enable Safari camera over HTTPS");
    }
    $("cam-diag").textContent = lines.join("\n");
  }

  async function scanLenses() {
    if (!navigator.mediaDevices || !navigator.mediaDevices.enumerateDevices) return;
    const devices = await navigator.mediaDevices.enumerateDevices();
    const cams = devices.filter((d) => d.kind === "videoinput");
    const sel = $("cam-select");
    const prev = sel.value;
    sel.innerHTML = "";
    if (!cams.length) {
      sel.innerHTML = `<option value="">Back Camera (default)</option>`;
      return;
    }
    cams.forEach((d, idx) => {
      const opt = document.createElement("option");
      opt.value = d.deviceId;
      opt.textContent = d.label || `Camera ${idx + 1}`;
      sel.appendChild(opt);
    });
    if (prev && cams.some((c) => c.deviceId === prev)) {
      sel.value = prev;
    }
  }

  function preferH264(transceiver) {
    if (!transceiver || !transceiver.setCodecPreferences || !RTCRtpSender.getCapabilities) return;
    const caps = RTCRtpSender.getCapabilities("video");
    if (!caps || !caps.codecs) return;
    const h264 = caps.codecs.filter((c) => c.mimeType.toLowerCase() === "video/h264");
    const others = caps.codecs.filter((c) => c.mimeType.toLowerCase() !== "video/h264");
    if (h264.length) {
      transceiver.setCodecPreferences([...h264, ...others]);
    }
  }

  // ---- Local P2P WebRTC Sender (VDO.Ninja architecture, 100% local LAN) ----
  const p2pPeers = new Map(); // rxId -> { pc, sender }
  let camWS = null;

  function sendCamTransform() {
    if (camWS && camWS.readyState === WebSocket.OPEN) {
      camWS.send(JSON.stringify({
        type: "transform",
        mirror_h: state.camMirrorH,
        flip_v: state.camFlipV,
        rotate: state.camRotate,
      }));
    }
  }

  function applyCamPreviewTransform() {
    const sx = state.camMirrorH ? -1 : 1;
    const sy = state.camFlipV ? -1 : 1;
    $("cam-preview").style.transform = `rotate(${state.camRotate}deg) scale(${sx}, ${sy})`;
    $("btn-cam-facing").textContent = state.camFacing === "user" ? "CAM: FRONT" : "CAM: BACK";
    $("btn-cam-mirror").classList.toggle("active", state.camMirrorH);
    $("btn-cam-flipv").classList.toggle("active", state.camFlipV);
    $("btn-cam-rot").textContent = `ROT: ${state.camRotate}°`;
    $("btn-cam-rot").classList.toggle("active", state.camRotate !== 0);
    sendCamTransform();
  }

  async function acquireCameraStream() {
    const [w, h] = $("cam-res").value.split("x").map(Number);
    const fps = Number($("cam-fps").value) || 30;
    const deviceId = $("cam-select").value;
    const videoConstraints = {
      width: { ideal: w },
      height: { ideal: h },
      frameRate: { ideal: fps, max: fps },
    };
    if (deviceId) {
      videoConstraints.deviceId = { exact: deviceId };
    } else {
      videoConstraints.facingMode = { ideal: state.camFacing };
    }
    return navigator.mediaDevices.getUserMedia({ video: videoConstraints, audio: false });
  }

  async function applyBitrate(sender) {
    if (!sender || !sender.getParameters) return;
    const [w] = $("cam-res").value.split("x").map(Number);
    const fps = Number($("cam-fps").value) || 30;
    const maxBitrate = w >= 3840 ? 18000000 : w >= 1920 ? 8000000 : w >= 1280 ? 4000000 : 1500000;
    try {
      const params = sender.getParameters();
      params.encodings = [{ maxBitrate, maxFramerate: fps }];
      await sender.setParameters(params);
    } catch {}
  }

  async function createOfferForReceiver(rxId) {
    if (!state.stream || !camWS || camWS.readyState !== WebSocket.OPEN) return;
    if (p2pPeers.has(rxId)) {
      try { p2pPeers.get(rxId).pc.close(); } catch {}
      p2pPeers.delete(rxId);
    }
    const pc = new RTCPeerConnection({ iceServers: [] });
    const track = state.stream.getVideoTracks()[0];
    const transceiver = pc.addTransceiver(track, { direction: "sendonly", streams: [state.stream] });
    preferH264(transceiver);
    await applyBitrate(transceiver.sender);

    pc.onicecandidate = (e) => {
      if (e.candidate && camWS && camWS.readyState === WebSocket.OPEN) {
        camWS.send(JSON.stringify({ type: "ice", target: rxId, candidate: e.candidate }));
      }
    };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === "failed" || pc.connectionState === "closed") {
        p2pPeers.delete(rxId);
      }
    };

    p2pPeers.set(rxId, { pc, sender: transceiver.sender });
    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);
    camWS.send(JSON.stringify({ type: "offer", target: rxId, sdp: pc.localDescription }));
    sendCamTransform();
  }

  // Seamless mid-stream camera / lens / resolution switch via RTCRtpSender.replaceTrack()!
  async function switchCameraTrack() {
    if (!state.camRunning) return;
    try {
      const newStream = await acquireCameraStream();
      const newTrack = newStream.getVideoTracks()[0];
      const oldStream = state.stream;
      state.stream = newStream;
      $("cam-preview").srcObject = newStream;

      for (const { sender } of p2pPeers.values()) {
        await sender.replaceTrack(newTrack);
        await applyBitrate(sender);
      }
      if (oldStream) {
        oldStream.getTracks().forEach((t) => t.stop());
      }
      await scanLenses();
      applyCamPreviewTransform();
      renderWebcamStatus(state.webcam || {});
    } catch (err) {
      showToast("Switch error: " + (err.message || err));
    }
  }

  async function startWebcam() {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      showToast("Open HTTPS (:8443) after /ca-setup for Safari camera");
      return;
    }
    stopWebcam();
    await requestWakeLock();
    applyCamPreviewTransform();

    try {
      const stream = await acquireCameraStream();
      state.stream = stream;
      $("vdo-frame").hidden = true;
      $("cam-preview").hidden = false;
      $("cam-preview").srcObject = stream;
      $("cam-idle-msg").hidden = true;

      await scanLenses();

      const proto = location.protocol === "https:" ? "wss:" : "ws:";
      camWS = new WebSocket(`${proto}//${location.host}/api/cam-ws?role=sender`);
      camWS.onopen = () => {
        sendCamTransform();
      };
      camWS.onmessage = async (ev) => {
        let msg;
        try { msg = JSON.parse(ev.data); } catch { return; }
        if (msg.type === "receiver_ready") {
          await createOfferForReceiver(msg.from);
        } else if (msg.type === "receiver_left") {
          const entry = p2pPeers.get(msg.from);
          if (entry) {
            try { entry.pc.close(); } catch {}
            p2pPeers.delete(msg.from);
          }
        } else if (msg.type === "answer") {
          const entry = p2pPeers.get(msg.from);
          if (entry && msg.sdp) {
            try { await entry.pc.setRemoteDescription(msg.sdp); } catch {}
          }
        } else if (msg.type === "ice") {
          const entry = p2pPeers.get(msg.from);
          if (entry && msg.candidate) {
            try { await entry.pc.addIceCandidate(msg.candidate); } catch {}
          }
        }
      };

      state.camRunning = true;
      updateCamButton();
      renderWebcamStatus(state.webcam || {});
      showToast("P2P Webcam LIVE");
    } catch (err) {
      stopWebcam();
      showToast("Cam error: " + (err.message || err));
    }
  }

  function stopWebcam() {
    state.camRunning = false;
    if (camWS) {
      try { camWS.close(); } catch {}
      camWS = null;
    }
    for (const { pc } of p2pPeers.values()) {
      try { pc.close(); } catch {}
    }
    p2pPeers.clear();
    if (state.stream) {
      state.stream.getTracks().forEach((t) => t.stop());
      state.stream = null;
    }
    $("cam-preview").srcObject = null;
    $("cam-preview").hidden = false;
    $("vdo-frame").hidden = true;
    $("cam-idle-msg").hidden = false;
    $("cam-oled-cover").hidden = true;
    state.oledCover = false;
    updateCamButton();
    renderWebcamStatus(state.webcam || {});
  }

  function updateCamButton() {
    const btn = $("btn-cam-toggle");
    btn.classList.toggle("live", state.camRunning);
    $("cam-toggle-label").textContent = state.camRunning ? "STOP WEBCAM" : "START WEBCAM";
    $("cam-toggle-sub").textContent = state.camRunning
      ? `Local P2P LIVE (${$("cam-res").value} · ${state.p2pReceivers || 0} OBS/PC)`
      : "Local P2P WebRTC → OBS / Browser (~40ms)";
  }

  // ---- WebSocket ----
  function sendWS(payload) {
    if (state.ws && state.ws.readyState === WebSocket.OPEN) {
      state.ws.send(JSON.stringify(payload));
    }
  }

  function connectWS() {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(`${proto}//${location.host}/api/ws`);
    state.ws = ws;

    ws.onopen = () => {
      $("conn-dot").classList.add("ok");
    };
    ws.onclose = () => {
      $("conn-dot").classList.remove("ok");
      setTimeout(connectWS, 1500);
    };
    ws.onmessage = (ev) => {
      let msg;
      try { msg = JSON.parse(ev.data); } catch { return; }
      switch (msg.type) {
        case "init":
          state.config = msg.data.config;
          state.presets = msg.data.presets || [];
          state.omarchyDetected = !!msg.data.omarchy_detected;
          state.p2pReceivers = (msg.data.cam_p2p && msg.data.cam_p2p.receivers) || 0;
          applyTheme(msg.data.theme);
          renderDeck();
          renderTelemetry(msg.data.telemetry);
          renderWebcamStatus(msg.data.webcam);
          renderOBS(msg.data.obs);
          updateCamButton();
          break;
        case "config":
          state.config = msg.data;
          renderDeck();
          renderThemeGrid();
          break;
        case "theme":
          applyTheme(msg.data);
          break;
        case "telemetry":
          renderTelemetry(msg.data);
          break;
        case "audio":
          renderAudio(msg.data);
          break;
        case "media":
          renderMedia(msg.data);
          break;
        case "obs":
          renderOBS(msg.data);
          break;
        case "phone_battery":
          renderPhoneBattery(msg.data);
          break;
        case "webcam":
          renderWebcamStatus(msg.data);
          break;
        case "cam_p2p":
          state.p2pReceivers = (msg.data && msg.data.receivers) || 0;
          updateCamButton();
          renderWebcamStatus(state.webcam || {});
          break;
        case "toast":
          if (msg.data && msg.data.message) showToast(msg.data.message);
          break;
      }
    };
  }

  // ---- UI Events ----
  document.querySelectorAll(".dock-btn[data-view]").forEach((btn) => {
    btn.onclick = () => {
      const target = btn.dataset.view;
      document.querySelectorAll(".dock-btn[data-view]").forEach((b) => b.classList.toggle("active", b === btn));
      document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${target}`));
    };
  });

  let volDragging = false;
  let lastVolSent = 0;
  function setFaderUI(pct) {
    const clamped = Math.min(100, Math.max(0, Math.round(pct)));
    $("vol-fill").style.height = `${clamped}%`;
    $("vol-thumb").style.bottom = `calc(${clamped}% - 4px)`;
    $("vol-slider").setAttribute("aria-valuenow", String(clamped));
    if ($("vol-fill-hm")) {
      $("vol-fill-hm").style.height = `${clamped}%`;
      $("vol-thumb-hm").style.bottom = `calc(${clamped}% - 4px)`;
      $("vol-slider-hm").setAttribute("aria-valuenow", String(clamped));
    }
  }
  function bindFader(elId, valId) {
    const el = $(elId);
    if (!el) return;
    const handlePointer = (clientY, forceSend) => {
      const rect = el.getBoundingClientRect();
      if (!rect.height) return;
      const ratio = (rect.bottom - clientY) / rect.height;
      const val = Math.min(100, Math.max(0, Math.round(ratio * 100)));
      setFaderUI(val);
      $(valId).textContent = `${val}%`;
      const now = Date.now();
      if (forceSend || now - lastVolSent >= 45) {
        lastVolSent = now;
        sendWS({ type: "volume", node: "sink", value: val });
      }
    };
    el.addEventListener("pointerdown", (e) => {
      volDragging = true;
      el.setPointerCapture(e.pointerId);
      handlePointer(e.clientY, true);
    });
    el.addEventListener("pointermove", (e) => {
      if (volDragging) handlePointer(e.clientY, false);
    });
    ["pointerup", "pointercancel"].forEach((ev) => {
      el.addEventListener(ev, (e) => {
        if (!volDragging) return;
        handlePointer(e.clientY, true);
        volDragging = false;
      });
    });
  }
  bindFader("vol-slider", "vol-val");
  bindFader("vol-slider-hm", "vol-val-hm");

  $("btn-mute-sink").onclick = () => sendWS({ type: "toggle_mute", node: "sink" });
  $("btn-mute-mic").onclick = () => sendWS({ type: "toggle_mute", node: "mic" });
  if ($("btn-mute-sink-hm")) $("btn-mute-sink-hm").onclick = () => sendWS({ type: "toggle_mute", node: "sink" });
  if ($("btn-mute-mic-hm")) $("btn-mute-mic-hm").onclick = () => sendWS({ type: "toggle_mute", node: "mic" });

  if ($("btn-hm-prev")) $("btn-hm-prev").onclick = () => sendWS({ type: "media", mode: "prev" });
  if ($("btn-hm-play")) $("btn-hm-play").onclick = () => sendWS({ type: "media", mode: "play-pause" });
  if ($("btn-hm-next")) $("btn-hm-next").onclick = () => sendWS({ type: "media", mode: "next" });

  $("btn-obs-launch").onclick = () => sendWS({ type: "obs", mode: "toggle_obs" });
  $("btn-obs-vcam").onclick = () => sendWS({ type: "obs", mode: "toggle_virtualcam" });
  $("btn-obs-rec").onclick = () => sendWS({ type: "obs", mode: "toggle_record" });
  $("btn-obs-pause").onclick = () => sendWS({ type: "obs", mode: "toggle_pause_record" });
  $("btn-obs-stream").onclick = () => sendWS({ type: "obs", mode: "toggle_stream" });

  // Report browser Battery API when supported (Android/Chrome; iOS uses USB ideviceinfo or /api/phone/battery)
  if (navigator.getBattery) {
    navigator.getBattery().then((bat) => {
      const pushBat = () => sendWS({
        type: "phone_battery",
        value: Math.round(bat.level * 100),
        charging: !!bat.charging,
      });
      pushBat();
      bat.addEventListener("levelchange", pushBat);
      bat.addEventListener("chargingchange", pushBat);
    }).catch(() => {});
  }

  $("btn-cam-toggle").onclick = () => (state.camRunning ? stopWebcam() : startWebcam());
  $("cam-select").onchange = () => { if (state.camRunning) switchCameraTrack(); };
  $("cam-res").onchange = () => { if (state.camRunning) switchCameraTrack(); };
  $("cam-fps").onchange = () => { if (state.camRunning) switchCameraTrack(); };

  $("btn-cam-facing").onclick = () => {
    state.camFacing = state.camFacing === "environment" ? "user" : "environment";
    $("cam-select").value = "";
    applyCamPreviewTransform();
    if (state.camRunning) switchCameraTrack();
  };
  $("btn-cam-mirror").onclick = () => {
    state.camMirrorH = !state.camMirrorH;
    applyCamPreviewTransform();
  };
  $("btn-cam-flipv").onclick = () => {
    state.camFlipV = !state.camFlipV;
    applyCamPreviewTransform();
  };
  $("btn-cam-rot").onclick = () => {
    state.camRotate = (state.camRotate + 90) % 360;
    applyCamPreviewTransform();
  };
  applyCamPreviewTransform();

  $("btn-cam-oled").onclick = () => {
    if (!state.camRunning) return showToast("Start webcam first");
    state.oledCover = !state.oledCover;
    $("cam-oled-cover").hidden = !state.oledCover;
  };
  $("cam-oled-cover").onclick = () => {
    state.oledCover = false;
    $("cam-oled-cover").hidden = true;
  };

  $("btn-oled-toggle").onclick = () => {
    if (!state.config) return;
    sendWS({ type: "set_theme", oled_black: !state.config.theme.oled_black });
  };
  $("btn-wakelock").onclick = () => requestWakeLock();

  function escapeHTML(str) {
    return String(str)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  connectWS();
})();
