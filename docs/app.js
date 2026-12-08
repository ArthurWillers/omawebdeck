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
    obs: null,
    discord: null,
    activeDashId: null,
    activePageId: null,
    wakeLock: null,
    stream: null,
    camRunning: false,
    oledCover: false,
    camFacing: "environment",
    camMirrorH: false,
    camFlipV: false,
    camRotate: 0,
    p2pReceivers: 0,
    focusSec: 25 * 60,
    focusRunning: false,
    clkDim: false,
    saverActive: false,
    saverSynced: false,
    saverGraceUntil: 0,
    hist: { cpu: [], ram: [], net: [] },
  };

  const SVG_PATHS = {
    terminal: '<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>',
    globe: '<circle cx="12" cy="12" r="9"/><line x1="3" y1="12" x2="21" y2="12"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18"/>',
    search: '<circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>',
    lock: '<rect x="5" y="11" width="14" height="10" rx="1"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
    grid: '<rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/>',
    camera: '<path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z"/><circle cx="12" cy="13" r="4"/>',
    mic: '<rect x="9" y="2" width="6" height="11" rx="3"/><path d="M5 10a7 7 0 0 0 14 0"/><line x1="12" y1="17" x2="12" y2="22"/>',
    volume: '<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/>',
    maximize: '<polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/><line x1="21" y1="3" x2="14" y2="10"/><line x1="3" y1="21" x2="10" y2="14"/>',
    palette: '<circle cx="12" cy="12" r="9"/><circle cx="9" cy="10" r="1"/><circle cx="15" cy="10" r="1"/><circle cx="12" cy="15" r="1"/>',
    image: '<rect x="3" y="3" width="18" height="18" rx="1"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/>',
    moon: '<path d="M21 12.79A9 9 0 1 1 11.21 3a7 7 0 0 0 9.79 9.79z"/>',
    coffee: '<path d="M18 8h1a4 4 0 0 1 0 8h-1"/><path d="M2 8h16v9a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4V8z"/><line x1="6" y1="2" x2="6" y2="5"/><line x1="10" y1="2" x2="10" y2="5"/><line x1="14" y1="2" x2="14" y2="5"/>',
    layers: '<polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 12 12 17 22 12"/><polyline points="2 17 12 22 22 17"/>',
    x: '<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>',
    prev: '<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" y1="19" x2="5" y2="5"/>',
    play: '<polygon points="6 3 20 12 6 21 6 3"/>',
    pause: '<rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/>',
    next: '<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" y1="5" x2="19" y2="19"/>',
  };

  function svgIcon(name, size = 14) {
    const inner = SVG_PATHS[name] || SVG_PATHS.grid;
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square" stroke-linejoin="miter" aria-hidden="true">${inner}</svg>`;
  }

  const $ = (id) => document.getElementById(id);

  if (location.protocol === "http:") {
    $("http-banner").hidden = false;
  }

  // ---- Clock & Standby ----
  function renderFocusTimer() {
    const el = $("focus-time");
    if (!el) return;
    const m = String(Math.floor(state.focusSec / 60)).padStart(2, "0");
    const s = String(state.focusSec % 60).padStart(2, "0");
    el.textContent = `${m}:${s}`;
    const pill = $("focus-pill");
    if (pill) pill.classList.toggle("running", state.focusRunning);
  }

  function updateClock() {
    const now = new Date();
    const hh = String(now.getHours()).padStart(2, "0");
    const mm = String(now.getMinutes()).padStart(2, "0");
    const ss = String(now.getSeconds()).padStart(2, "0");
    $("clock").textContent = `${hh}:${mm}`;
    $("standby-time").textContent = `${hh}:${mm}`;
    if ($("standby-secs")) $("standby-secs").textContent = ss;
    if ($("standby-sec-fill")) $("standby-sec-fill").style.width = `${(now.getSeconds() / 60) * 100}%`;
    $("standby-date").textContent = now.toLocaleDateString(undefined, {
      weekday: "short",
      day: "2-digit",
      month: "short",
      year: "numeric",
    });

    if (state.focusRunning) {
      if (state.focusSec > 0) {
        state.focusSec -= 1;
        renderFocusTimer();
        if (state.focusSec === 0) {
          state.focusRunning = false;
          renderFocusTimer();
          showToast("Focus timer finished!");
        }
      }
    }
  }
  updateClock();
  renderFocusTimer();
  setInterval(updateClock, 1000);

  // Wire static Standby media buttons with SVG icons
  document.querySelectorAll("#view-clock [data-media-act]").forEach((b) => {
    const act = b.dataset.mediaAct;
    b.innerHTML = svgIcon(act === "play-pause" ? "play" : act, 14);
    b.onclick = () => sendWS({ type: "media", mode: act });
  });

  // ---- Sparklines ----
  function pushHist(arr, val) {
    arr.push(val);
    if (arr.length > MAX_HIST) arr.shift();
  }

  function drawSpark(svg, values, colorVar, fixedMax) {
    if (!svg || values.length < 2) return;
    const maxVal = fixedMax || Math.max(10, ...values);
    const w = 200;
    const h = 38;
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

  // ---- Keep Awake (Wake Lock API + iOS NoSleep MP4 + keepalive) ----
  let noSleepActive = false;
  async function requestWakeLock() {
    const vid = $("nosleep-video");
    if (vid) {
      try {
        vid.muted = true;
        vid.playsInline = true;
        vid.loop = true;
        if (vid.paused) {
          await vid.play();
        }
        noSleepActive = !vid.paused;
      } catch {}
    }
    if ("wakeLock" in navigator && !state.wakeLock) {
      try {
        state.wakeLock = await navigator.wakeLock.request("screen");
        state.wakeLock.addEventListener("release", () => {
          state.wakeLock = null;
        });
      } catch {}
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") requestWakeLock();
  });
  ["touchstart", "click"].forEach((ev) => {
    document.addEventListener(ev, () => {
      requestWakeLock();
    }, { passive: true });
  });
  setInterval(() => {
    if (document.visibilityState === "visible") requestWakeLock();
  }, 15000);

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
  }

  function renderThemeGrid() {}

  // ---- Shared Tile & Volume Fader Builders ----
  function applyGridPlacement(el, item) {
    const w = item.w || item.span || 1;
    const h = item.h || item.rows || 1;
    if (item.x > 0) {
      el.style.gridColumn = `${item.x} / span ${w}`;
    } else if (w > 1) {
      el.style.gridColumn = `span ${w}`;
    }
    if (item.y > 0) {
      el.style.gridRow = `${item.y} / span ${h}`;
    } else if (h > 1) {
      el.style.gridRow = `span ${h}`;
    }
  }

  function createTileButton(btn) {
    const el = document.createElement("button");
    el.className = "tile";
    if (btn.color) el.style.setProperty("--tile-color", `var(--${btn.color}, var(--accent))`);
    applyGridPlacement(el, btn);
    const iconMarkup = svgIcon(btn.icon, 14);
    el.innerHTML = `
      <div class="tile-top">
        <span class="tile-icon">${iconMarkup}</span>
        <span class="tile-sub">${escapeHTML(btn.kind || "")}</span>
      </div>
      <div>
        <div class="tile-label">${escapeHTML(btn.label)}</div>
        ${btn.sub ? `<div class="tile-sub">${escapeHTML(btn.sub)}</div>` : ""}
      </div>
    `;
    let pressTimer = null;
    let repeatTimer = null;
    let longFired = false;
    const isRepeatable = !!(btn.repeat || (btn.kind === "audio" && (btn.command === "vol-up" || btn.command === "vol-down")));

    const firePrimary = () => {
      el.classList.add("pressed");
      setTimeout(() => el.classList.remove("pressed"), 120);
      if (navigator.vibrate) navigator.vibrate(10);
      sendWS({ type: "action", button_id: btn.id });
    };

    el.addEventListener("pointerdown", () => {
      longFired = false;
      clearTimeout(pressTimer);
      clearInterval(repeatTimer);
      if (isRepeatable) {
        pressTimer = setTimeout(() => {
          longFired = true;
          firePrimary();
          repeatTimer = setInterval(firePrimary, 140);
        }, 420);
      } else if (btn.long_kind || btn.id === "lock") {
        pressTimer = setTimeout(() => {
          longFired = true;
          if (navigator.vibrate) navigator.vibrate([15, 30, 15]);
          if (btn.id === "lock" && !btn.long_kind) {
            sendWS({ type: "screensaver", mode: "toggle" });
          } else {
            sendWS({ type: "action", button_id: btn.id, mode: "long" });
          }
        }, 550);
      }
    });

    const cancelHold = () => {
      clearTimeout(pressTimer);
      clearInterval(repeatTimer);
    };
    el.addEventListener("pointerup", cancelHold);
    el.addEventListener("pointercancel", cancelHold);
    el.addEventListener("pointerleave", cancelHold);

    el.onclick = () => {
      if (longFired) return;
      firePrimary();
    };
    return el;
  }

  let volDragging = false;
  let lastVolDragEnd = 0;
  let lastVolSent = 0;

  function updateAllAudioUI(a) {
    const avail = !!(a && a.available);
    const vol = avail ? Math.min(100, Math.max(0, a.volume)) : 0;
    const volText = avail ? (a.muted ? "MUTE" : `${vol}%`) : "--%";
    const micText = avail ? (a.mic_muted ? "MIC OFF" : "MIC ON") : "MIC";

    document.querySelectorAll("[data-audio-panel]").forEach((panel) => {
      panel.hidden = !avail;
    });
    document.querySelectorAll("[data-mute-sink]").forEach((el) => { el.classList.toggle("muted", !!(a && a.muted)); });
    document.querySelectorAll("[data-mute-mic]").forEach((el) => {
      el.classList.toggle("muted", !!(a && a.mic_muted));
      el.textContent = micText;
    });
    if (!volDragging && Date.now() - lastVolDragEnd > 500) {
      document.querySelectorAll("[data-vol-val]").forEach((el) => { el.textContent = volText; });
      updateFaderPositions(vol);
    }
  }

  function updateFaderPositions(pct) {
    const clamped = Math.min(100, Math.max(0, Math.round(pct)));
    document.querySelectorAll(".vol-fader").forEach((fader) => {
      const fill = fader.querySelector(".vol-fill");
      const thumb = fader.querySelector(".vol-thumb");
      if (fill) fill.style.height = `${clamped}%`;
      if (thumb) thumb.style.bottom = `calc(${clamped}% - 4px)`;
      fader.setAttribute("aria-valuenow", String(clamped));
    });
  }

  function bindVerticalFader(faderEl) {
    const handlePointer = (clientY, forceSend) => {
      const rect = faderEl.getBoundingClientRect();
      if (!rect.height) return;
      const ratio = (rect.bottom - clientY) / rect.height;
      const val = Math.min(100, Math.max(0, Math.round(ratio * 100)));
      updateFaderPositions(val);
      document.querySelectorAll("[data-vol-val]").forEach((el) => { el.textContent = `${val}%`; });
      const now = Date.now();
      if (forceSend || now - lastVolSent >= 80) {
        lastVolSent = now;
        sendWS({ type: "volume", node: "sink", value: val });
      }
    };
    faderEl.addEventListener("pointerdown", (e) => {
      volDragging = true;
      faderEl.setPointerCapture(e.pointerId);
      handlePointer(e.clientY, true);
    });
    faderEl.addEventListener("pointermove", (e) => {
      if (volDragging) handlePointer(e.clientY, false);
    });
    ["pointerup", "pointercancel"].forEach((ev) => {
      faderEl.addEventListener(ev, (e) => {
        if (!volDragging) return;
        handlePointer(e.clientY, true);
        volDragging = false;
        lastVolDragEnd = Date.now();
      });
    });
  }

  // Bind the static fader in DECK view
  const deckAudioBar = $("audio-bar");
  deckAudioBar.setAttribute("data-audio-panel", "1");
  $("vol-val").setAttribute("data-vol-val", "1");
  $("btn-mute-sink").setAttribute("data-mute-sink", "1");
  $("btn-mute-mic").setAttribute("data-mute-mic", "1");
  $("btn-mute-sink").onclick = () => sendWS({ type: "toggle_mute", node: "sink" });
  $("btn-mute-mic").onclick = () => sendWS({ type: "toggle_mute", node: "mic" });
  bindVerticalFader($("vol-slider"));

  // ---- Configurable Dashboards Renderer ----
  function renderDashboards() {
    if (!state.config) return;
    const dashes = (state.config.dashboards && state.config.dashboards.length)
      ? state.config.dashboards
      : [{ id: "home", title: "HOME", columns: 3, widgets: [{ type: "cpu" }, { type: "ram" }, { type: "net" }] }];

    if (!state.activeDashId || !dashes.some((d) => d.id === state.activeDashId)) {
      state.activeDashId = dashes[0].id;
    }
    renderPageDots();

    const tabs = $("dash-tabs");
    tabs.innerHTML = "";
    for (const d of dashes) {
      const b = document.createElement("button");
      b.className = "tab-btn" + (d.id === state.activeDashId ? " active" : "");
      b.textContent = d.title || d.id.toUpperCase();
      b.onclick = () => {
        state.activeDashId = d.id;
        renderDashboards();
      };
      tabs.appendChild(b);
    }

    const dash = dashes.find((d) => d.id === state.activeDashId) || dashes[0];
    $("dash-meta").textContent = `${dash.title || dash.id} · ${dash.columns || 3} cols`;

    const grid = $("dash-grid");
    grid.style.setProperty("--dash-cols", String(dash.columns || 3));
    if (dash.rows && dash.rows > 0) {
      grid.style.gridTemplateRows = `repeat(${dash.rows}, minmax(0, 1fr))`;
    } else {
      grid.style.gridTemplateRows = "";
    }
    grid.innerHTML = "";

    for (const w of dash.widgets || []) {
      const el = buildWidget(w);
      applyGridPlacement(el, w);
      grid.appendChild(el);
    }

    // Populate with latest data immediately
    if (state.telemetry) updateDashboardData(state.telemetry);
    if (state.obs) updateOBSWidgets(state.obs);
  }

  function buildWidget(w) {
    const type = (w.type || "").toLowerCase();
    const wrap = document.createElement("div");

    switch (type) {
      case "cpu":
        wrap.className = "widget w-cpu";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "CPU")}</span><span class="w-val w-big" data-bind="cpu-val">--%</span></div>
          <svg class="spark" data-spark="cpu" viewBox="0 0 200 38" preserveAspectRatio="none"></svg>
          <div class="w-foot"><span data-bind="temp">--°C</span><span data-bind="load">LOAD --</span></div>
          <div class="w-hint">Double-tap for CPU details</div>`;
        wrap.addEventListener("dblclick", openCPUDetailModal);
        return wrap;

      case "ram":
        wrap.className = "widget w-ram";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "MEMORY & DISK")}</span><span class="w-val" data-bind="ram-val">--%</span></div>
          <svg class="spark" data-spark="ram" viewBox="0 0 200 38" preserveAspectRatio="none"></svg>
          <div class="w-foot"><span data-bind="ram-mb">-- GB</span><span data-bind="disk">DSK --%</span></div>
          <div class="bar-track"><div class="bar-fill" data-bind="disk-bar"></div></div>`;
        return wrap;

      case "net":
        wrap.className = "widget w-net";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "NETWORK")}</span><span class="w-val" data-bind="net-val">↓0 ↑0</span></div>
          <svg class="spark" data-spark="net" viewBox="0 0 200 38" preserveAspectRatio="none"></svg>
          <div class="w-foot"><span data-bind="host">--</span><span data-bind="uptime">UP --</span></div>`;
        return wrap;

      case "gpu":
        wrap.className = "widget w-gpu";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "GPU & POWER")}</span><span class="w-val" data-bind="gpu-val">--</span></div>
          <div class="kv-list">
            <div class="kv"><span>GPU</span><b data-bind="gpu-name">--</b></div>
            <div class="kv"><span>VRAM</span><b data-bind="gpu-vram">--</b></div>
            <div class="kv"><span>BATTERY</span><b data-bind="bat">--</b></div>
          </div>`;
        return wrap;

      case "procs":
        wrap.className = "widget w-procs";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "TOP PROCESSES")}</span><span class="w-sub">CPU / MEM</span></div>
          <div class="proc-list" data-bind="procs"></div>`;
        return wrap;

      case "host":
        wrap.className = "widget w-gpu";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "HOST & CAM")}</span><span class="w-sub" data-bind="os">--</span></div>
          <div class="kv-list">
            <div class="kv"><span>KERNEL</span><b data-bind="kernel">--</b></div>
            <div class="kv"><span>UPTIME</span><b data-bind="uptime">--</b></div>
            <div class="kv"><span>OBS</span><b data-bind="obs-summary">OFF</b></div>
          </div>`;
        return wrap;

      case "media":
        wrap.className = "widget w-media";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "NOW PLAYING")}</span><span class="w-sub" data-bind="media-player">MPRIS</span></div>
          <div class="media-meta">
            <div class="media-title" data-bind="media-title">Nothing playing</div>
            <div class="media-artist" data-bind="media-artist">--</div>
          </div>
          <div class="ctrl-row">
            <button class="chip-btn icon-btn" data-media-act="prev" aria-label="Previous">${svgIcon("prev", 14)}</button>
            <button class="chip-btn chip-accent icon-btn" data-media-act="play-pause" aria-label="Play or Pause">${svgIcon("play", 14)}</button>
            <button class="chip-btn icon-btn" data-media-act="next" aria-label="Next">${svgIcon("next", 14)}</button>
          </div>`;
        wrap.querySelectorAll("[data-media-act]").forEach((b) => {
          b.onclick = () => sendWS({ type: "media", mode: b.dataset.mediaAct });
        });
        return wrap;

      case "deck_quick": {
        wrap.className = "dash-quick-wrap";
        const gridEl = document.createElement("div");
        gridEl.className = "dash-quick-grid";
        const pages = state.config.pages || [];
        const page = pages.find((p) => p.id === w.deck_id) || pages[0];
        if (page) {
          gridEl.style.gridTemplateColumns = `repeat(${Math.min(3, page.columns || 3)}, minmax(0, 1fr))`;
          for (const btn of (page.buttons || []).slice(0, 9)) {
            gridEl.appendChild(createTileButton(btn));
          }
        }
        wrap.appendChild(gridEl);

        const audioAside = document.createElement("aside");
        audioAside.className = "audio-vertical";
        audioAside.setAttribute("data-audio-panel", "1");
        audioAside.innerHTML = `
          <button class="chip" data-mute-sink="1" title="Toggle Output Mute">VOL<br><span data-vol-val="1">--%</span></button>
          <div class="vol-fader" role="slider" aria-label="Volume" aria-valuemin="0" aria-valuemax="100" aria-valuenow="50">
            <div class="vol-fill"></div>
            <div class="vol-thumb"></div>
          </div>
          <button class="chip" data-mute-mic="1" title="Toggle Mic Mute">MIC</button>`;
        audioAside.querySelector("[data-mute-sink]").onclick = () => sendWS({ type: "toggle_mute", node: "sink" });
        audioAside.querySelector("[data-mute-mic]").onclick = () => sendWS({ type: "toggle_mute", node: "mic" });
        bindVerticalFader(audioAside.querySelector(".vol-fader"));
        wrap.appendChild(audioAside);
        return wrap;
      }

      case "obs_controls":
        wrap.className = "obs-left";
        wrap.innerHTML = `
          <div class="obs-bar">
            <div class="obs-status-group">
              <span class="ctrl-label">OBS</span>
              <span class="chip" data-obs="conn">OFFLINE</span>
              <span class="metric" data-obs="fps" hidden>-- FPS</span>
              <span class="metric" data-obs="cpu" hidden>CPU --%</span>
            </div>
            <button class="chip-btn" data-obs-act="toggle_obs" hidden>STOP OBS</button>
          </div>
          <div class="obs-offline-card" data-obs="offline-card">
            <div class="obs-offline-title" data-obs="offline-title">OBS Studio is offline</div>
            <div class="obs-offline-sub" data-obs="offline-sub">Start OBS to control Virtual Cam, Stream, Record, Scenes &amp; Audio.</div>
            <button class="tile obs-tile obs-start-hero" data-obs-act="toggle_obs" data-obs="start-hero">
              <span class="tile-label">START OBS</span>
              <span class="tile-sub">Virtual Cam · Tray</span>
            </button>
          </div>
          <div class="obs-connected-body" data-obs="connected-body" hidden>
            <div class="obs-actions">
              <button class="tile obs-tile" data-obs-act="toggle_virtualcam" data-obs-tile="vcam">
                <span class="tile-label">VIRTUAL CAM</span>
                <span class="tile-sub" data-obs="vcam-sub">OFF</span>
              </button>
              <button class="tile obs-tile" data-obs-act="toggle_stream" data-obs-tile="stream">
                <span class="tile-label">STREAM</span>
                <span class="tile-sub" data-obs="stream-sub">OFFLINE</span>
              </button>
              <button class="tile obs-tile" data-obs-act="toggle_record" data-obs-tile="rec">
                <span class="tile-label">RECORD</span>
                <span class="tile-sub" data-obs="rec-sub">IDLE</span>
              </button>
              <button class="tile obs-tile" data-obs-act="toggle_pause_record" data-obs-tile="pause">
                <span class="tile-label">PAUSE REC</span>
                <span class="tile-sub" data-obs="pause-sub">START REC FIRST</span>
              </button>
              <button class="tile obs-tile" data-obs-act="toggle_studio" data-obs-tile="studio">
                <span class="tile-label">STUDIO MODE</span>
                <span class="tile-sub" data-obs="studio-sub">OFF</span>
              </button>
              <button class="tile obs-tile obs-tile-accent" data-obs-act="transition" data-obs-tile="transition" hidden>
                <span class="tile-label">TRANSITION</span>
                <span class="tile-sub" data-obs="transition-sub">PVW → LIVE</span>
              </button>
              <button class="tile obs-tile" data-obs-act="toggle_replay" data-obs-tile="replay" hidden>
                <span class="tile-label">REPLAY BUF</span>
                <span class="tile-sub" data-obs="replay-sub">OFF</span>
              </button>
              <button class="tile obs-tile obs-tile-accent" data-obs-act="save_replay" data-obs-tile="save-replay">
                <span class="tile-label">SAVE REPLAY</span>
                <span class="tile-sub" data-obs="save-replay-sub">CLIP</span>
              </button>
            </div>
            <div class="obs-mixer" data-obs="mixer" hidden></div>
          </div>`;
        wrap.querySelectorAll("[data-obs-act]").forEach((b) => {
          b.onclick = () => {
            const act = b.dataset.obsAct;
            if ((act === "toggle_stream" && state.obs && state.obs.streaming) ||
                (act === "toggle_obs" && state.obs && (state.obs.streaming || state.obs.recording))) {
              showConfirmModal(
                act === "toggle_stream" ? "STOP LIVE STREAM" : "STOP OBS STUDIO",
                "OBS is currently live/recording. Stopping it will end the active session immediately.",
                () => sendWS({ type: "obs", mode: act })
              );
              return;
            }
            sendWS({ type: "obs", mode: act });
          };
        });
        return wrap;

      case "obs_scenes":
        wrap.className = "obs-right";
        wrap.innerHTML = `
          <div class="widget obs-scenes-card">
            <div class="w-head"><span class="w-title">${escapeHTML(w.title || "SCENES")}</span><span class="w-sub" data-obs="scene-cur">--</span></div>
            <div class="obs-scenes" data-obs="scenes"></div>
            <div class="obs-scenes-empty" data-obs="scenes-empty">Connect OBS to load scenes.</div>
          </div>
          <div class="cam-diag" data-obs="diag" hidden></div>`;
        return wrap;

      case "discord_voice":
        wrap.className = "widget dc-widget";
        wrap.innerHTML = `
          <div class="w-head">
            <span class="w-title">${escapeHTML(w.title || "DISCORD VOICE")}</span>
            <div class="dc-controls">
              <span class="chip" data-dc="chan">OFFLINE</span>
              <button class="chip-btn" data-dc-act="toggle-mute" hidden>MUTE</button>
              <button class="chip-btn" data-dc-act="toggle-deaf" hidden>DEAF</button>
            </div>
          </div>
          <div class="dc-empty" data-dc="empty">Waiting for Discord...</div>
          <div class="dc-members" data-dc="list" hidden></div>
        `;
        wrap.querySelectorAll("[data-dc-act]").forEach((btn) => {
          btn.onclick = () => sendWS({ type: "discord", mode: btn.dataset.dcAct });
        });
        return wrap;

      case "clock":
        wrap.className = "widget w-clock";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "CLOCK")}</span><span class="w-sub" data-bind="desk-date">--</span></div>
          <div class="w-big" data-bind="desk-clock">00:00</div>
          <div class="w-ctx">LOCAL TIME</div>`;
        return wrap;

      case "pomodoro":
        wrap.className = "widget w-pomo";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "FOCUS TIMER")}</span><span class="w-sub" data-bind="pomo-stage">FOCUS</span></div>
          <div class="pomo-wrap">
            <svg class="pomo-ring" viewBox="0 0 60 60">
              <circle class="pomo-ring-bg" cx="30" cy="30" r="24"/>
              <circle class="pomo-ring-fg" data-bind="pomo-ring" cx="30" cy="30" r="24" stroke-dasharray="150.8" stroke-dashoffset="0"/>
            </svg>
            <div>
              <div class="w-big" data-bind="pomo-time">25:00</div>
              <div class="ctrl-row" style="margin-top:4px;">
                <button class="chip-btn chip-accent" data-pomo-act="toggle">START</button>
                <button class="chip-btn" data-pomo-act="reset">RESET</button>
                <button class="chip-btn" data-pomo-act="skip">SKIP</button>
              </div>
            </div>
          </div>`;
        wrap.querySelectorAll("[data-pomo-act]").forEach((b) => {
          b.onclick = () => handlePomoAction(b.dataset.pomoAct);
        });
        return wrap;

      case "disks":
        wrap.className = "widget w-disks";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "STORAGE")}</span><span class="w-val" data-bind="disk">--%</span></div>
          <div class="w-big" data-bind="disk-gb">-- GB</div>
          <div class="bar-track"><div class="bar-fill" data-bind="disk-bar"></div></div>
          <div class="w-ctx" data-bind="disk-ctx">Root filesystem</div>`;
        return wrap;

      case "summary":
        wrap.className = "summary-strip";
        wrap.innerHTML = `<span data-bind="summary-line">Waiting for telemetry...</span><span class="w-hint" data-bind="summary-right">LOCAL</span>`;
        return wrap;

      case "phone_battery":
        wrap.className = "widget w-phone-bat";
        wrap.innerHTML = `
          <div class="w-head"><span class="w-title">${escapeHTML(w.title || "PHONE BATTERY")}</span><span class="w-sub" data-bind="phone-bat-state">--</span></div>
          <div class="w-big" data-bind="phone-bat-big">--%</div>
          <div class="w-ctx" data-bind="phone-bat-ctx">Send via POST /api/phone/battery</div>`;
        return wrap;

      default:
        wrap.className = "widget";
        wrap.innerHTML = `<div class="w-head"><span class="w-title">${escapeHTML(type.toUpperCase())}</span></div><div class="w-sub">Unknown widget</div>`;
        return wrap;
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
    if (page.rows && page.rows > 0) {
      grid.style.gridTemplateRows = `repeat(${page.rows}, minmax(0, 1fr))`;
    } else {
      grid.style.gridTemplateRows = "";
    }
    grid.innerHTML = "";
    for (const btn of page.buttons || []) {
      grid.appendChild(createTileButton(btn));
    }
  }

  // ---- Telemetry & Live Widget Updaters ----
  function fmtRate(kbps) {
    if (kbps >= 1024) return `${(kbps / 1024).toFixed(1)}M`;
    return `${Math.round(kbps)}K`;
  }

  function setBind(name, text) {
    document.querySelectorAll(`[data-bind="${name}"]`).forEach((el) => { el.textContent = text; });
  }

  function updateDashboardData(t) {
    setBind("cpu-val", `${t.cpu_percent.toFixed(1)}%`);
    setBind("temp", t.temp_c > 0 ? `${t.temp_c.toFixed(1)}°C` : "--°C");
    setBind("load", `LOAD ${t.load_avg || "--"}`);
    document.querySelectorAll('[data-spark="cpu"]').forEach((s) => drawSpark(s, state.hist.cpu, "--blue", 100));

    setBind("ram-val", `${t.ram_percent.toFixed(1)}%`);
    setBind("ram-mb", `${(t.ram_used_mb / 1024).toFixed(1)} / ${(t.ram_total_mb / 1024).toFixed(1)} GB`);
    setBind("disk", `DSK ${Math.round(t.disk_percent)}%`);
    setBind("disk-gb", `${(t.disk_used_gb || 0).toFixed(0)} / ${(t.disk_total_gb || 0).toFixed(0)} GB`);
    const wsCount = (t.hyprland && t.hyprland.workspaces) ? t.hyprland.workspaces.length : 0;
    const winTitle = (t.hyprland && t.hyprland.active_title) ? t.hyprland.active_title : "desktop";
    const obsTag = state.obs && state.obs.streaming ? " · OBS LIVE" : (state.obs && state.obs.recording ? " · OBS REC" : "");
    setBind("summary-line", `${wsCount} workspaces · win: ${winTitle}${obsTag}`);

    const pb = t.phone_battery;
    if (pb && pb.available) {
      setBind("phone-bat-big", `${pb.percent}%`);
      setBind("phone-bat-state", pb.charging ? "CHARGING" : "DISCHARGING");
      setBind("phone-bat-ctx", pb.charging ? "Charging via " + (pb.source || "USB/Wi-Fi") : "On battery");
      if ($("aod-bat")) $("aod-bat").textContent = `PHONE ${pb.percent}%${pb.charging ? " +" : ""}`;
    } else {
      setBind("phone-bat-big", "--%");
      setBind("phone-bat-state", "UNAVAILABLE");
      setBind("phone-bat-ctx", "Send via POST /api/phone/battery");
    }

    const now = new Date();
    const hhmm = now.toTimeString().slice(0, 5);
    const dateStr = now.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" });
    setBind("desk-clock", hhmm);
    setBind("desk-date", dateStr);
    if ($("aod-time")) $("aod-time").textContent = hhmm;
    if ($("aod-date")) $("aod-date").textContent = dateStr;
    document.querySelectorAll('[data-bind="disk-bar"]').forEach((b) => {
      b.style.width = `${Math.min(100, Math.round(t.disk_percent))}%`;
    });
    document.querySelectorAll('[data-spark="ram"]').forEach((s) => drawSpark(s, state.hist.ram, "--magenta", 100));

    setBind("net-val", `↓${fmtRate(t.net_rx_kbps || 0)} ↑${fmtRate(t.net_tx_kbps || 0)}`);
    setBind("host", t.hostname || "--");
    setBind("uptime", `UP ${t.uptime || "--"}`);
    setBind("os", (t.os || "linux").toUpperCase());
    setBind("kernel", t.kernel || "--");
    document.querySelectorAll('[data-spark="net"]').forEach((s) => drawSpark(s, state.hist.net, "--cyan", 0));

    if (t.gpu && t.gpu.available) {
      if (t.gpu.sleeping) {
        setBind("gpu-val", "D3COLD");
        setBind("gpu-name", t.gpu.name || "NVIDIA dGPU");
        setBind("gpu-vram", "Sleeping");
      } else {
        setBind("gpu-val", `${Math.round(t.gpu.util_pct)}% · ${Math.round(t.gpu.temp_c)}°C`);
        setBind("gpu-name", t.gpu.name || "NVIDIA");
        setBind("gpu-vram", `${t.gpu.mem_used_mb} / ${t.gpu.mem_total_mb} MB`);
      }
    } else {
      setBind("gpu-val", "iGPU");
      setBind("gpu-name", "Integrated");
      setBind("gpu-vram", "Shared");
    }
    setBind("bat", t.battery_pct >= 0 ? `${t.battery_pct}% (${t.battery_status || "AC"})` : "AC Power");

    document.querySelectorAll('[data-bind="procs"]').forEach((procEl) => {
      procEl.innerHTML = "";
      for (const p of t.top_procs || []) {
        const row = document.createElement("div");
        row.className = "proc-row";
        row.innerHTML = `<span class="proc-name">${escapeHTML(p.name)}</span><span class="proc-cpu">${p.cpu.toFixed(1)}%</span><span class="proc-mem">${p.mem.toFixed(1)}%</span>`;
        procEl.appendChild(row);
      }
    });

    updateMediaWidgets(t.media);
  }

  function updateMediaWidgets(m) {
    state.media = m;
    const avail = !!(m && m.available);
    setBind("media-player", avail ? `${(m.player || "MPRIS").toUpperCase()} · ${(m.status || "").toUpperCase()}` : "MPRIS");
    setBind("media-title", avail ? (m.title || "Active player") : "Nothing playing");
    setBind("media-artist", avail ? (m.artist || "--") : "Open a media player (MPRIS)");
    document.querySelectorAll('[data-media-act]').forEach((b) => {
      b.disabled = !avail;
      b.classList.toggle("is-disabled", !avail);
      b.title = avail ? "" : "Open a media player (MPRIS)";
    });
    document.querySelectorAll('[data-media-act="play-pause"]').forEach((b) => {
      b.innerHTML = (avail && m.status === "Playing") ? svgIcon("pause", 14) : svgIcon("play", 14);
    });
    evaluateRules();
  }

  function updateOBSWidgets(o) {
    if (!o) return;
    state.obs = o;
    const summary = o.recording ? "OBS REC" : (o.streaming ? "OBS LIVE" : (o.virtual_cam ? "OBS VCAM" : (o.connected ? "OBS ON" : "OBS OFF")));
    setBind("obs-summary", summary);
    if ($("st-obs")) $("st-obs").textContent = summary;

    document.querySelectorAll('[data-obs="conn"]').forEach((el) => {
      el.textContent = o.connected ? "CONNECTED" : (o.process_running ? "STARTING" : "OFFLINE");
      el.classList.toggle("muted", !o.connected);
    });
    document.querySelectorAll('[data-obs="fps"]').forEach((el) => {
      el.hidden = !o.connected;
      if (o.connected) el.textContent = `${o.fps || 0} FPS`;
    });
    document.querySelectorAll('[data-obs="cpu"]').forEach((el) => {
      el.hidden = !o.connected;
      if (o.connected) el.textContent = `CPU ${o.cpu || 0}%`;
    });
    document.querySelectorAll('[data-obs-act="toggle_obs"]').forEach((b) => {
      if (b.dataset.obs === "start-hero") {
        b.hidden = !!o.process_running;
        return;
      }
      b.hidden = !o.process_running;
      b.textContent = "STOP OBS";
    });

    document.querySelectorAll('[data-obs="offline-card"]').forEach((el) => { el.hidden = !!o.connected; });
    document.querySelectorAll('[data-obs="connected-body"]').forEach((el) => { el.hidden = !o.connected; });
    document.querySelectorAll('[data-obs="offline-title"]').forEach((el) => {
      el.textContent = o.process_running ? "Connecting to OBS WebSocket..." : "OBS Studio is offline";
    });
    document.querySelectorAll('[data-obs="offline-sub"]').forEach((el) => {
      el.textContent = o.error || (o.process_running
        ? "Waiting for obs-websocket on port 4455."
        : "Launch OBS to control Virtual Cam, Stream, Record, Scenes & Audio.");
    });

    document.querySelectorAll('[data-obs-tile="vcam"]').forEach((el) => el.classList.toggle("on", !!o.virtual_cam));
    document.querySelectorAll('[data-obs="vcam-sub"]').forEach((el) => { el.textContent = o.virtual_cam ? "ACTIVE" : "OFF"; });
    document.querySelectorAll('[data-obs-tile="rec"]').forEach((el) => el.classList.toggle("rec", !!o.recording));
    document.querySelectorAll('[data-obs="rec-sub"]').forEach((el) => { el.textContent = o.recording ? (o.record_time || "REC") : "IDLE"; });

    document.querySelectorAll('[data-obs-tile="pause"]').forEach((el) => {
      el.hidden = false;
      el.disabled = !o.recording;
      el.classList.toggle("is-disabled", !o.recording);
      el.classList.toggle("on", !!o.record_paused);
      el.title = o.recording ? "" : "Start recording first";
    });
    document.querySelectorAll('[data-obs="pause-sub"]').forEach((el) => {
      el.textContent = !o.recording ? "START REC FIRST" : (o.record_paused ? "PAUSED" : "ACTIVE");
    });

    document.querySelectorAll('[data-obs-tile="stream"]').forEach((el) => el.classList.toggle("rec", !!o.streaming));
    document.querySelectorAll('[data-obs="stream-sub"]').forEach((el) => { el.textContent = o.streaming ? (o.stream_time || "LIVE") : "OFFLINE"; });

    document.querySelectorAll('[data-obs-tile="studio"]').forEach((el) => el.classList.toggle("on", !!o.studio_mode));
    document.querySelectorAll('[data-obs="studio-sub"]').forEach((el) => { el.textContent = o.studio_mode ? "ON" : "OFF"; });
    document.querySelectorAll('[data-obs-tile="transition"]').forEach((el) => { el.hidden = !o.studio_mode; });

    document.querySelectorAll('[data-obs-tile="replay"]').forEach((el) => {
      el.hidden = !o.replay_available;
      el.classList.toggle("on", !!o.replay_active);
    });
    document.querySelectorAll('[data-obs="replay-sub"]').forEach((el) => { el.textContent = o.replay_active ? "ACTIVE" : "OFF"; });
    document.querySelectorAll('[data-obs-tile="save-replay"]').forEach((el) => {
      el.hidden = false;
      el.disabled = !o.replay_active;
      el.classList.toggle("is-disabled", !o.replay_active);
      el.title = o.replay_active ? "" : "Enable Replay Buffer first";
    });
    document.querySelectorAll('[data-obs="save-replay-sub"]').forEach((el) => {
      el.textContent = o.replay_active ? "CLIP" : "REPLAY OFF";
    });
    evaluateRules();

    document.querySelectorAll('[data-obs="mixer"]').forEach((mx) => {
      const inputs = o.audio_inputs || [];
      mx.hidden = !o.connected || inputs.length === 0;
      if (mx.hidden) {
        mx.dataset.sig = "";
        return;
      }
      const sig = inputs.map((inp) => `${inp.name}:${inp.muted ? 1 : 0}`).join("|");
      if (mx.dataset.sig === sig) return;
      mx.dataset.sig = sig;
      mx.innerHTML = "";
      for (const inp of inputs) {
        const b = document.createElement("button");
        b.className = "obs-mix-btn" + (inp.muted ? " muted" : " active");
        b.innerHTML = `<span class="obs-mix-name">${escapeHTML(inp.name)}</span><span class="obs-mix-state">${inp.muted ? "MUTED" : "ON"}</span>`;
        b.onclick = () => sendWS({ type: "obs", mode: "toggle_input_mute", arg: inp.name });
        mx.appendChild(b);
      }
    });

    document.querySelectorAll('[data-obs="scene-cur"]').forEach((el) => {
      if (!o.connected) { el.textContent = "--"; return; }
      el.textContent = o.studio_mode && o.preview_scene
        ? `LIVE: ${o.current_scene || "--"} · PVW: ${o.preview_scene}`
        : (o.current_scene || "--");
    });

    document.querySelectorAll('[data-obs="scenes-empty"]').forEach((el) => {
      el.hidden = !!(o.connected && o.scenes && o.scenes.length);
      if (!o.connected) el.textContent = "Connect OBS to load scenes.";
      else if (!o.scenes || !o.scenes.length) el.textContent = "No scenes found in OBS.";
    });

    document.querySelectorAll('[data-obs="scenes"]').forEach((scEl) => {
      if (!o.connected) {
        if (scEl.dataset.sig !== "") {
          scEl.dataset.sig = "";
          scEl.innerHTML = "";
        }
        return;
      }
      const sig = `${o.studio_mode ? 1 : 0}|${o.current_scene || ""}|${o.preview_scene || ""}|${(o.scenes || []).join(",")}`;
      if (scEl.dataset.sig === sig) return;
      scEl.dataset.sig = sig;
      scEl.innerHTML = "";
      for (const name of o.scenes || []) {
        const isLive = name === o.current_scene;
        const isPvw = !!o.studio_mode && name === o.preview_scene;
        const b = document.createElement("button");
        b.className = "scene-btn" + (isLive ? " active" : "") + (isPvw ? " preview" : "");
        const badge = isLive ? "LIVE" : (isPvw ? "PVW" : "");
        b.innerHTML = `<span class="scene-name">${escapeHTML(name)}</span>${badge ? `<span class="scene-badge">${badge}</span>` : ""}`;
        b.onclick = () => {
          if (o.studio_mode) {
            sendWS({ type: "obs", mode: isPvw ? "transition" : "preview_scene", arg: name });
          } else {
            sendWS({ type: "obs", mode: "scene", arg: name });
          }
        };
        scEl.appendChild(b);
      }
    });

    document.querySelectorAll('[data-obs="diag"]').forEach((el) => {
      if (o.error && o.connected) {
        el.hidden = false;
        el.textContent = `OBS: ${o.error}`;
      } else {
        el.hidden = true;
      }
    });
  }

  function renderPhoneBattery(pb) {
    const el = $("m-phone-bat");
    if (!el) return;
    if (pb && pb.available) {
      el.hidden = false;
      el.textContent = `PHONE ${pb.percent}%${pb.charging ? "+" : ""}`;
    } else {
      el.hidden = true;
    }
  }

  function renderTelemetry(t) {
    if (!t) return;
    state.telemetry = t;

    $("m-cpu").textContent = `CPU ${Math.round(t.cpu_percent)}%`;
    $("m-ram").textContent = `RAM ${Math.round(t.ram_percent)}%`;
    $("m-temp").textContent = t.temp_c > 0 ? `${Math.round(t.temp_c)}°C` : "--°C";

    const bat = $("m-bat");
    if (t.battery_pct >= 0) {
      bat.hidden = false;
      bat.textContent = `BAT ${t.battery_pct}%${t.battery_status === "Charging" ? "+" : ""}`;
    } else {
      bat.hidden = true;
    }

    if (Array.isArray(t.history) && state.hist.cpu.length === 0) {
      for (const s of t.history) {
        pushHist(state.hist.cpu, s.cpu || 0);
        pushHist(state.hist.ram, s.ram || 0);
        pushHist(state.hist.net, (s.net_rx || 0) + (s.net_tx || 0));
      }
    } else {
      pushHist(state.hist.cpu, t.cpu_percent);
      pushHist(state.hist.ram, t.ram_percent);
      pushHist(state.hist.net, (t.net_rx_kbps || 0) + (t.net_tx_kbps || 0));
    }

    updateDashboardData(t);

    $("st-cpu").textContent = `${Math.round(t.cpu_percent)}%`;
    if ($("st-cpu-pct")) $("st-cpu-pct").textContent = `${Math.round(t.cpu_percent)}%`;
    if ($("st-cpu-bar")) $("st-cpu-bar").style.width = `${Math.min(100, Math.max(0, t.cpu_percent))}%`;
    $("st-ram").textContent = `${Math.round(t.ram_percent)}%`;
    if ($("st-ram-bar")) $("st-ram-bar").style.width = `${Math.min(100, Math.max(0, t.ram_percent))}%`;
    $("st-temp").textContent = t.temp_c > 0 ? `${Math.round(t.temp_c)}°C` : "--°C";
    if ($("st-net")) $("st-net").textContent = `↓${fmtRate(t.net_rx_kbps || 0)} ↑${fmtRate(t.net_tx_kbps || 0)}`;
    if ($("st-up")) $("st-up").textContent = t.uptime || "--";
    if ($("st-bat-row") && $("st-bat")) {
      if (t.battery_pct >= 0) {
        $("st-bat-row").hidden = false;
        $("st-bat").textContent = `${t.battery_pct}%${t.battery_status === "Charging" ? "+" : ""}`;
      } else {
        $("st-bat-row").hidden = true;
      }
    }
    syncScreensaverState(!!t.screensaver_active);

    const wsStrip = $("ws-strip");
    const wsBar = $("ws-bar");
    if (t.hyprland && t.hyprland.available) {
      if (wsBar) wsBar.hidden = false;
      $("st-ws").textContent = `WS ${t.hyprland.active_workspace}`;
      if ($("st-win")) $("st-win").textContent = t.hyprland.active_title || t.hyprland.active_class || "--";
      const mons = t.hyprland.monitors;
      const sig = mons && mons.length
        ? mons.map((m) => `${m.name}:${m.focused ? 1 : 0}:${m.active_ws}:${(m.workspaces || []).join(",")}:${(m.empty_workspaces || []).join(",")}`).join("|")
        : `g:${t.hyprland.active_workspace}:${(t.hyprland.workspaces || []).join(",")}`;

      // Only rebuild DOM when workspace/monitor state actually changes (prevents dropped taps!)
      if (wsStrip.dataset.sig !== sig) {
        wsStrip.dataset.sig = sig;
        wsStrip.innerHTML = "";
        if (mons && mons.length) {
          mons.forEach((m, mIdx) => {
            if (mIdx > 0) {
              const sep = document.createElement("span");
              sep.className = "ws-sep";
              wsStrip.appendChild(sep);
            }
            const tag = document.createElement("span");
            tag.className = "ws-mon-tag" + (m.focused ? " focused" : "");
            tag.textContent = m.name.replace(/-A-\d+$|-\d+$/, "");
            wsStrip.appendChild(tag);

            const emptySet = new Set(m.empty_workspaces || []);
            const list = (m.workspaces && m.workspaces.length) ? m.workspaces : [m.active_ws];
            for (const id of list) {
              const pill = document.createElement("button");
              const isFocusedWS = m.focused && id === m.active_ws;
              const isMonActive = !m.focused && id === m.active_ws;
              const isEmpty = emptySet.has(id);
              pill.className = "ws-pill"
                + (isFocusedWS ? " active" : (isMonActive ? " mon-active" : ""))
                + (isEmpty ? " empty" : "");
              pill.innerHTML = isEmpty ? `${id}<span class="ws-empty-dot">○</span>` : String(id);
              pill.title = `${m.name} · WS ${id}${isEmpty ? " (empty)" : ""}`;
              pill.onclick = () => sendWS({ type: "workspace", value: id, arg: m.name });
              wsStrip.appendChild(pill);
            }
          });
        } else {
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
        }
      }
      $("active-win").textContent = t.hyprland.active_title || t.hyprland.active_class || "";
    }

    updateAllAudioUI(t.audio);
    renderPhoneBattery(t.phone_battery);
  }

  // ---- Webcam Status & Local P2P WebRTC ----
  function renderWebcamStatus(st) {
    if (st) state.webcam = st;
    const pill = $("cam-pill");
    const rxCount = state.p2pReceivers || 0;
    const isLive = !!state.camRunning;
    pill.textContent = isLive ? `CAM LIVE (${rxCount})` : "CAM OFF";
    pill.classList.toggle("live", isLive);
    if ($("st-cam")) $("st-cam").textContent = isLive ? `LIVE (${rxCount})` : "OFF";

    const port = (state.config && state.config.server && state.config.server.http_helper_port) || 8442;
    const rxUrl = `http://127.0.0.1:${port}/cam-receiver`;
    $("cam-device-label").textContent = rxCount > 0 ? `${rxCount} OBS/PC receiver connected` : `Open ${rxUrl} in OBS Browser Source`;

    let actualRes = $("cam-res").value;
    if (isLive && state.stream) {
      const tr = state.stream.getVideoTracks()[0];
      if (tr && tr.getSettings) {
        const s = tr.getSettings();
        if (s.width && s.height) actualRes = `${s.width}×${s.height}${s.frameRate ? " @ " + Math.round(s.frameRate) + "fps" : ""}`;
      }
    }
    const lines = [
      `MODE      : LOCAL P2P WebRTC (Safari ↔ OBS/Browser)`,
      `STATE     : ${isLive ? `LIVE · ACTUAL ${actualRes}` : "STANDBY"}`,
      `RECEIVERS : ${rxCount} connected`,
      `OBS URL   : ${rxUrl}`,
    ];
    if (location.protocol !== "https:") lines.push("HTTPS     : Open /ca-setup to enable Safari camera over HTTPS");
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
    if (prev && cams.some((c) => c.deviceId === prev)) sel.value = prev;
  }

  function preferH264(transceiver) {
    if (!transceiver || !transceiver.setCodecPreferences || !RTCRtpSender.getCapabilities) return;
    const caps = RTCRtpSender.getCapabilities("video");
    if (!caps || !caps.codecs) return;
    const h264 = caps.codecs.filter((c) => c.mimeType.toLowerCase() === "video/h264");
    const others = caps.codecs.filter((c) => c.mimeType.toLowerCase() !== "video/h264");
    if (h264.length) transceiver.setCodecPreferences([...h264, ...others]);
  }

  const p2pPeers = new Map();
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
    const videoConstraints = { width: { ideal: w }, height: { ideal: h }, frameRate: { ideal: fps, max: fps } };
    if (deviceId) videoConstraints.deviceId = { exact: deviceId };
    else videoConstraints.facingMode = { ideal: state.camFacing };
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
      if (pc.connectionState === "failed" || pc.connectionState === "closed") p2pPeers.delete(rxId);
    };

    p2pPeers.set(rxId, { pc, sender: transceiver.sender });
    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);
    camWS.send(JSON.stringify({ type: "offer", target: rxId, sdp: pc.localDescription }));
    sendCamTransform();
  }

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
      if (oldStream) oldStream.getTracks().forEach((t) => t.stop());
      await scanLenses();
      applyCamPreviewTransform();
      renderWebcamStatus();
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
      $("cam-preview").srcObject = stream;
      $("cam-idle-msg").hidden = true;
      await scanLenses();

      const proto = location.protocol === "https:" ? "wss:" : "ws:";
      camWS = new WebSocket(`${proto}//${location.host}/api/cam-ws?role=sender`, wsProtocols());
      camWS.onopen = () => sendCamTransform();
      camWS.onmessage = async (ev) => {
        let msg;
        try { msg = JSON.parse(ev.data); } catch { return; }
        if (msg.type === "receiver_ready") await createOfferForReceiver(msg.from);
        else if (msg.type === "receiver_left") {
          const entry = p2pPeers.get(msg.from);
          if (entry) { try { entry.pc.close(); } catch {} p2pPeers.delete(msg.from); }
        } else if (msg.type === "answer") {
          const entry = p2pPeers.get(msg.from);
          if (entry && msg.sdp) { try { await entry.pc.setRemoteDescription(msg.sdp); } catch {} }
        } else if (msg.type === "ice") {
          const entry = p2pPeers.get(msg.from);
          if (entry && msg.candidate) { try { await entry.pc.addIceCandidate(msg.candidate); } catch {} }
        }
      };

      state.camRunning = true;
      updateCamButton();
      renderWebcamStatus();
      showToast("P2P Webcam LIVE");
    } catch (err) {
      stopWebcam();
      showToast("Cam error: " + (err.message || err));
    }
  }

  function stopWebcam() {
    state.camRunning = false;
    if (camWS) { try { camWS.close(); } catch {} camWS = null; }
    for (const { pc } of p2pPeers.values()) { try { pc.close(); } catch {} }
    p2pPeers.clear();
    if (state.stream) { state.stream.getTracks().forEach((t) => t.stop()); state.stream = null; }
    $("cam-preview").srcObject = null;
    $("cam-idle-msg").hidden = false;
    $("cam-oled-cover").hidden = true;
    state.oledCover = false;
    updateCamButton();
    renderWebcamStatus();
  }

  function updateCamButton() {
    const btn = $("btn-cam-toggle");
    btn.classList.toggle("live", state.camRunning);
    $("cam-toggle-label").textContent = state.camRunning ? "STOP WEBCAM" : "START WEBCAM";
    $("cam-toggle-sub").textContent = state.camRunning
      ? `Local P2P LIVE (${$("cam-res").value} · ${state.p2pReceivers || 0} OBS/PC)`
      : "Local P2P WebRTC → OBS / Browser (~40ms)";
  }

  function getAuthToken() {
    return localStorage.getItem("owd_token") || "";
  }

  async function tryAutoPairFromHash() {
    const hash = location.hash || "";
    if (!hash.startsWith("#pair=")) return false;
    const tok = decodeURIComponent(hash.slice(6)).trim();
    history.replaceState(null, "", location.pathname + location.search);
    if (!tok) return false;
    const name = /iPhone|iPad/.test(navigator.userAgent) ? "iPhone" : "Browser";
    try {
      const resp = await fetch("/api/pair", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ token: tok, device_name: name }),
      });
      const data = await resp.json();
      if (resp.ok && data.token) {
        localStorage.setItem("owd_token", data.token);
        return true;
      }
    } catch {}
    return false;
  }

  function wsProtocols() {
    const tok = getAuthToken();
    return tok ? ["omawebdeck.v1", "bearer." + tok] : ["omawebdeck.v1"];
  }

  function showPairingModal(reason) {
    const ov = $("pair-overlay");
    if (!ov) return;
    ov.hidden = false;
    ov.style.display = "flex";
    const errEl = $("pair-err");
    if (reason && errEl) {
      errEl.textContent = reason;
      errEl.hidden = false;
    }
    const nameInput = $("pair-device-name");
    if (nameInput && !nameInput.value) {
      nameInput.value = /iPhone|iPad/.test(navigator.userAgent) ? "iPhone" : "Browser";
    }
  }

  function hidePairingModal() {
    const ov = $("pair-overlay");
    if (!ov) return;
    ov.hidden = true;
    ov.style.display = "none";
  }

  let pairPollTimer = null;

  if ($("btn-pair-request")) {
    $("btn-pair-request").onclick = async () => {
      const name = ($("pair-device-name").value || "").trim() || (/iPhone|iPad/.test(navigator.userAgent) ? "iPhone" : "Browser");
      const errEl = $("pair-err");
      const box = $("pair-code-box");
      const codeEl = $("pair-code-val");
      clearInterval(pairPollTimer);
      try {
        const resp = await fetch("/api/pair/request", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ device_name: name }),
        });
        const data = await resp.json();
        if (!resp.ok || !data.id || !data.code) {
          errEl.textContent = data.error || "Could not request pairing";
          errEl.hidden = false;
          return;
        }
        errEl.hidden = true;
        codeEl.textContent = data.code.slice(0, 3) + " " + data.code.slice(3);
        box.hidden = false;

        pairPollTimer = setInterval(async () => {
          try {
            const sr = await fetch(`/api/pair/status?id=${encodeURIComponent(data.id)}`);
            const sd = await sr.json();
            if (sd.status === "approved" && sd.token) {
              clearInterval(pairPollTimer);
              localStorage.setItem("owd_token", sd.token);
              box.hidden = true;
              hidePairingModal();
              connectWS();
            } else if (sd.status === "denied" || sd.status === "expired") {
              clearInterval(pairPollTimer);
              box.hidden = true;
              errEl.textContent = sd.status === "denied" ? "Pairing denied on desktop." : "Pairing code expired. Try again.";
              errEl.hidden = false;
            }
          } catch {}
        }, 1000);
      } catch (err) {
        errEl.textContent = "Network error: " + (err.message || err);
        errEl.hidden = false;
      }
    };
  }

  if ($("btn-pair-submit")) {
    $("btn-pair-submit").onclick = async () => {
      const tok = ($("pair-token-input").value || "").trim();
      const name = ($("pair-device-name").value || "").trim() || "iPhone";
      const errEl = $("pair-err");
      if (!tok) {
        errEl.textContent = "Enter the pairing token from desktop terminal.";
        errEl.hidden = false;
        return;
      }
      try {
        const resp = await fetch("/api/pair", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ token: tok, device_name: name }),
        });
        const data = await resp.json();
        if (!resp.ok || !data.token) {
          errEl.textContent = data.error || "Pairing failed";
          errEl.hidden = false;
          return;
        }
        localStorage.setItem("owd_token", data.token);
        $("pair-token-input").value = "";
        errEl.hidden = true;
        hidePairingModal();
        connectWS();
      } catch (err) {
        errEl.textContent = "Network error: " + (err.message || err);
        errEl.hidden = false;
      }
    };
  }

  // ---- WebSocket ----
  let wsBackoffMs = 1500;
  let pendingCmd = null;

  function sendWS(payload) {
    if (state.ws && state.ws.readyState === WebSocket.OPEN) {
      state.ws.send(JSON.stringify(payload));
    } else {
      pendingCmd = payload;
      showToast("Reconnecting...");
    }
  }

  function connectWS() {
    if (state.ws && (state.ws.readyState === WebSocket.OPEN || state.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(`${proto}//${location.host}/api/ws`, wsProtocols());
    state.ws = ws;
    let opened = false;
    ws.onopen = () => {
      opened = true;
      wsBackoffMs = 1500;
      $("conn-dot").classList.add("ok");
      if ($("conn-label")) {
        $("conn-label").textContent = "ONLINE";
        $("conn-label").className = "conn-label ok";
      }
      hidePairingModal();
      if (pendingCmd) {
        const cmd = pendingCmd;
        pendingCmd = null;
        ws.send(JSON.stringify(cmd));
      }
    };
    ws.onclose = async () => {
      $("conn-dot").classList.remove("ok");
      if ($("conn-label")) {
        $("conn-label").textContent = "RECONNECTING";
        $("conn-label").className = "conn-label warn";
      }
      state.ws = null;
      if (!opened) {
        // Check if auth failed (401) vs server offline
        try {
          const hdrs = getAuthToken() ? { Authorization: "Bearer " + getAuthToken() } : {};
          const r = await fetch("/api/info", { headers: hdrs });
          if (r.status === 401) {
            localStorage.removeItem("owd_token");
            showPairingModal("Device authorization required.");
            return;
          }
        } catch {}
      }
      setTimeout(connectWS, wsBackoffMs);
      wsBackoffMs = Math.min(wsBackoffMs * 1.5, 10000);
    };
    ws.onmessage = (ev) => {
      let msg;
      try { msg = JSON.parse(ev.data); } catch { return; }
      switch (msg.type) {
        case "session_expired":
          localStorage.removeItem("owd_token");
          showPairingModal("Session expired due to inactivity. Re-pair to continue.");
          break;
        case "clients_count":
          if ($("clients-badge")) {
            const c = (msg.data && msg.data.count) || 1;
            $("clients-badge").textContent = `${c} DEV`;
            $("clients-badge").hidden = c <= 1;
          }
          break;
        case "init":
          state.config = msg.data.config;
          state.presets = msg.data.presets || [];
          state.omarchyDetected = !!msg.data.omarchy_detected;
          state.p2pReceivers = (msg.data.cam_p2p && msg.data.cam_p2p.receivers) || 0;
          state.obs = msg.data.obs;
          state.discord = msg.data.discord;
          if ($("clients-badge")) {
            const c = msg.data.clients_count || 1;
            $("clients-badge").textContent = `${c} DEV`;
            $("clients-badge").hidden = c <= 1;
          }
          applyTheme(msg.data.theme);
          renderDashboards();
          renderDeck();
          renderTelemetry(msg.data.telemetry);
          renderWebcamStatus(msg.data.webcam);
          updateOBSWidgets(msg.data.obs);
          updateDiscordWidgets(msg.data.discord);
          updateCamButton();
          break;
        case "config":
          state.config = msg.data;
          renderDashboards();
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
          updateAllAudioUI(msg.data);
          break;
        case "media":
          updateMediaWidgets(msg.data);
          break;
        case "obs":
          updateOBSWidgets(msg.data);
          break;
        case "discord":
          updateDiscordWidgets(msg.data);
          break;
        case "screensaver":
          syncScreensaverState(!!(msg.data && msg.data.active));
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
          renderWebcamStatus();
          break;
        case "toast":
          if (msg.data && msg.data.message) showToast(msg.data.message);
          break;
      }
    };
  }

  function switchView(target) {
    document.querySelectorAll(".dock-btn[data-view]").forEach((b) => b.classList.toggle("active", b.dataset.view === target));
    document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${target}`));
  }

  // ---- UI Events ----
  document.querySelectorAll(".dock-btn[data-view]").forEach((btn) => {
    btn.onclick = () => switchView(btn.dataset.view);
  });

  document.querySelectorAll("#view-clock [data-jump]").forEach((el) => {
    el.onclick = () => switchView(el.dataset.jump);
  });

  if ($("btn-focus-toggle")) {
    $("btn-focus-toggle").onclick = () => {
      if (state.focusSec <= 0) state.focusSec = 25 * 60;
      state.focusRunning = !state.focusRunning;
      renderFocusTimer();
    };
  }
  if ($("btn-focus-reset")) {
    $("btn-focus-reset").onclick = () => {
      state.focusRunning = false;
      state.focusSec = 25 * 60;
      renderFocusTimer();
    };
  }
  if ($("btn-clk-dim")) {
    $("btn-clk-dim").onclick = () => {
      state.clkDim = !state.clkDim;
      $("standby-grid").classList.toggle("dimmed", state.clkDim);
      $("btn-clk-dim").classList.toggle("chip-accent", state.clkDim);
    };
  }
  if ($("btn-clk-saver")) {
    $("btn-clk-saver").onclick = () => {
      state.saverGraceUntil = Date.now() + 4500;
      openScreensaver(true);
      sendWS({ type: "screensaver", mode: "start" });
    };
  }
  if ($("screensaver-overlay")) {
    $("screensaver-overlay").onclick = () => {
      const wasSynced = state.saverSynced;
      closeScreensaver();
      if (wasSynced) {
        sendWS({ type: "screensaver", mode: "stop" });
      }
    };
  }

  // ---- Synced OLED Black Screensaver ----
  function syncScreensaverState(pcActive) {
    if (pcActive && !state.saverActive) {
      openScreensaver(true);
    } else if (!pcActive && state.saverActive && state.saverSynced) {
      if (Date.now() < state.saverGraceUntil) return;
      closeScreensaver();
    } else if (pcActive && state.saverActive) {
      state.saverSynced = true;
    }
  }

  function openScreensaver(synced) {
    const overlay = $("screensaver-overlay");
    if (!overlay) return;
    state.saverActive = true;
    state.saverSynced = !!synced;
    overlay.hidden = false;
  }

  function closeScreensaver() {
    const overlay = $("screensaver-overlay");
    state.saverActive = false;
    state.saverSynced = false;
    state.saverGraceUntil = 0;
    if (overlay) overlay.hidden = true;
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
  $("btn-cam-mirror").onclick = () => { state.camMirrorH = !state.camMirrorH; applyCamPreviewTransform(); };
  $("btn-cam-flipv").onclick = () => { state.camFlipV = !state.camFlipV; applyCamPreviewTransform(); };
  $("btn-cam-rot").onclick = () => { state.camRotate = (state.camRotate + 90) % 360; applyCamPreviewTransform(); };
  applyCamPreviewTransform();

  $("btn-cam-oled").onclick = () => {
    if (!state.camRunning) return showToast("Start webcam first");
    state.oledCover = !state.oledCover;
    $("cam-oled-cover").hidden = !state.oledCover;
  };
  $("cam-oled-cover").onclick = () => { state.oledCover = false; $("cam-oled-cover").hidden = true; };

  if (navigator.getBattery) {
    navigator.getBattery().then((bat) => {
      const pushBat = () => sendWS({ type: "phone_battery", value: Math.round(bat.level * 100), charging: !!bat.charging });
      pushBat();
      bat.addEventListener("levelchange", pushBat);
      bat.addEventListener("chargingchange", pushBat);
    }).catch(() => {});
  }

  function updateDiscordWidgets(dc) {
    if (dc) state.discord = dc;
    const d = state.discord;
    document.querySelectorAll(".dc-widget").forEach((w) => {
      const chanEl = w.querySelector('[data-dc="chan"]');
      const emptyEl = w.querySelector('[data-dc="empty"]');
      const listEl = w.querySelector('[data-dc="list"]');
      const muteBtn = w.querySelector('[data-dc-act="toggle-mute"]');
      const deafBtn = w.querySelector('[data-dc-act="toggle-deaf"]');
      if (!chanEl || !emptyEl || !listEl) return;

      if (!d || !d.configured) {
        chanEl.textContent = "SETUP";
        chanEl.className = "chip";
        emptyEl.hidden = false;
        emptyEl.textContent = "Add [discord] enabled=true, client_id & client_secret in config.toml";
        listEl.hidden = true;
        if (muteBtn) muteBtn.hidden = true;
        if (deafBtn) deafBtn.hidden = true;
        return;
      }

      if (!d.running) {
        chanEl.textContent = "OFFLINE";
        chanEl.className = "chip";
        emptyEl.hidden = false;
        emptyEl.textContent = "Discord Desktop is not running";
        listEl.hidden = true;
        if (muteBtn) muteBtn.hidden = true;
        if (deafBtn) deafBtn.hidden = true;
        return;
      }

      if (!d.connected) {
        chanEl.textContent = "AUTH";
        chanEl.className = "chip";
        emptyEl.hidden = false;
        emptyEl.textContent = d.error || "Connecting to Discord RPC...";
        listEl.hidden = true;
        if (muteBtn) muteBtn.hidden = true;
        if (deafBtn) deafBtn.hidden = true;
        return;
      }

      if (muteBtn) {
        muteBtn.hidden = false;
        muteBtn.classList.toggle("chip-danger", !!d.self_mute);
        muteBtn.textContent = d.self_mute ? "MUTED" : "MUTE";
      }
      if (deafBtn) {
        deafBtn.hidden = false;
        deafBtn.classList.toggle("chip-danger", !!d.self_deaf);
        deafBtn.textContent = d.self_deaf ? "DEAFENED" : "DEAF";
      }

      if (!d.channel_id) {
        chanEl.textContent = "IDLE";
        chanEl.className = "chip";
        emptyEl.hidden = false;
        emptyEl.textContent = "Connected · Join a voice channel to see call members";
        listEl.hidden = true;
        return;
      }

      chanEl.textContent = d.channel_name || "VOICE";
      chanEl.className = "chip chip-accent";

      const members = d.members || [];
      if (!members.length) {
        emptyEl.hidden = false;
        emptyEl.textContent = "In voice channel (no participants yet)";
        listEl.hidden = true;
        return;
      }

      emptyEl.hidden = true;
      listEl.hidden = false;
      listEl.innerHTML = members
        .map((m) => {
          const initials = escapeHTML((m.nick || m.username || "?").slice(0, 2).toUpperCase());
          const avatarHTML = m.avatar
            ? `<img class="dc-avatar" src="${escapeHTML(m.avatar)}" alt="" loading="lazy">`
            : `<span class="dc-avatar dc-initials">${initials}</span>`;
          const flags = [];
          if (m.deaf) flags.push("DEAF");
          else if (m.mute) flags.push("MUTE");
          const flagHTML = flags.length ? `<span class="dc-flag">${flags.join(" ")}</span>` : "";
          return `
            <div class="dc-member${m.speaking ? " speaking" : ""}${m.mute || m.deaf ? " muted" : ""}">
              <div class="dc-avatar-wrap">${avatarHTML}</div>
              <span class="dc-name">${escapeHTML(m.nick || m.username)}</span>
              ${flagHTML}
            </div>
          `;
        })
        .join("");
    });
  }

  function escapeHTML(str) {
    return String(str).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
  }

  // ---- CPU Details Modal, All Pages Overview, Confirmation, Pomodoro, AOD, Rules & Tour ----
  function openCPUDetailModal() {
    const m = $("cpu-detail-modal");
    const body = $("cpu-detail-body");
    if (!m || !body || !state.telemetry) return;
    const t = state.telemetry;
    const procs = (t.top_procs || []).slice(0, 5).map((p) => `${p.name} (${p.cpu.toFixed(1)}%)`).join(", ") || "--";
    body.innerHTML = `
      <div class="kv"><span>HOSTNAME</span><b>${escapeHTML(t.hostname || "--")}</b></div>
      <div class="kv"><span>OS / KERNEL</span><b>${escapeHTML((t.os || "linux") + " " + (t.kernel || ""))}</b></div>
      <div class="kv"><span>CPU USAGE</span><b>${t.cpu_percent.toFixed(1)}%</b></div>
      <div class="kv"><span>TEMPERATURE</span><b>${t.temp_c > 0 ? t.temp_c.toFixed(1) + "°C" : "--"}</b></div>
      <div class="kv"><span>LOAD AVERAGE</span><b>${escapeHTML(t.load_avg || "--")}</b></div>
      <div class="kv"><span>MEMORY</span><b>${(t.ram_used_mb / 1024).toFixed(1)} / ${(t.ram_total_mb / 1024).toFixed(1)} GB (${t.ram_percent.toFixed(0)}%)</b></div>
      <div class="kv"><span>TOP PROCESSES</span><b>${escapeHTML(procs)}</b></div>`;
    m.hidden = false;
  }
  if ($("btn-close-cpu-modal")) $("btn-close-cpu-modal").onclick = () => { $("cpu-detail-modal").hidden = true; };

  function showConfirmModal(title, bodyText, onAllow) {
    const m = $("confirm-modal");
    if (!m) { onAllow(); return; }
    $("confirm-title").textContent = title;
    $("confirm-body").textContent = bodyText;
    m.hidden = false;
    $("btn-confirm-deny").onclick = () => { m.hidden = true; };
    $("btn-confirm-allow").onclick = () => { m.hidden = true; onAllow(); };
  }

  function renderPageDots() {
    const dots = $("page-dots");
    if (!dots || !state.config) return;
    const dashes = state.config.dashboards || [];
    if (dashes.length <= 1) {
      dots.hidden = true;
      return;
    }
    dots.hidden = false;
    dots.innerHTML = "";
    for (const d of dashes) {
      const b = document.createElement("button");
      b.className = "page-dot" + (d.id === state.activeDashId ? " active" : "");
      b.title = d.title || d.id;
      b.onclick = () => {
        state.activeDashId = d.id;
        switchView("dash");
        renderDashboards();
        renderPageDots();
      };
      dots.appendChild(b);
    }
  }

  function openPagesOverview() {
    const m = $("pages-overview-modal");
    if (!m || !state.config) return;
    const dashGrid = $("overview-dashes");
    const deckGrid = $("overview-decks");
    dashGrid.innerHTML = "";
    deckGrid.innerHTML = "";

    for (const d of (state.config.dashboards || [])) {
      const card = document.createElement("button");
      card.className = "page-mini" + (d.id === state.activeDashId ? " active" : "");
      card.innerHTML = `<div class="page-mini-title">${escapeHTML(d.title || d.id)}</div><div class="page-mini-sub">${(d.widgets || []).length} widgets</div>`;
      card.onclick = () => {
        state.activeDashId = d.id;
        switchView("dash");
        renderDashboards();
        renderPageDots();
        m.hidden = true;
      };
      dashGrid.appendChild(card);
    }
    for (const p of (state.config.pages || [])) {
      const card = document.createElement("button");
      card.className = "page-mini" + (p.id === state.activePageId ? " active" : "");
      card.innerHTML = `<div class="page-mini-title">${escapeHTML(p.title || p.id)}</div><div class="page-mini-sub">${(p.buttons || []).length} buttons</div>`;
      card.onclick = () => {
        state.activePageId = p.id;
        switchView("deck");
        renderDeck();
        m.hidden = true;
      };
      deckGrid.appendChild(card);
    }
    m.hidden = false;
  }

  if ($("btn-all-pages")) $("btn-all-pages").onclick = openPagesOverview;
  if ($("btn-close-pages-modal")) $("btn-close-pages-modal").onclick = () => { $("pages-overview-modal").hidden = true; };
  if ($("btn-enter-aod")) $("btn-enter-aod").onclick = () => { $("pages-overview-modal").hidden = true; $("aod-overlay").hidden = false; };
  if ($("btn-exit-aod")) $("btn-exit-aod").onclick = () => { $("aod-overlay").hidden = true; };

  let rulesPausedUntil = 0;
  let ruleCountdownTimer = null;
  let activeRuleKey = "";
  if ($("btn-pause-rules")) {
    $("btn-pause-rules").onclick = () => {
      rulesPausedUntil = Date.now() + 3600 * 1000;
      clearInterval(ruleCountdownTimer);
      if ($("rule-banner")) $("rule-banner").hidden = true;
      $("pages-overview-modal").hidden = true;
      showToast("Rules paused for 1 hour");
    };
  }

  function proposeRuleSwitch(key, label, targetType, targetID) {
    if (Date.now() < rulesPausedUntil || activeRuleKey === key) return;
    if (targetType === "dashboard" && state.activeDashId === targetID) return;
    if (targetType === "page" && state.activePageId === targetID) return;
    const banner = $("rule-banner");
    if (!banner) return;

    activeRuleKey = key;
    let secs = 3;
    $("rule-banner-text").textContent = `${label}: switching in ${secs}s`;
    banner.hidden = false;
    clearInterval(ruleCountdownTimer);

    const applySwitch = () => {
      clearInterval(ruleCountdownTimer);
      banner.hidden = true;
      if (targetType === "dashboard") {
        state.activeDashId = targetID;
        switchView("dash");
        renderDashboards();
        renderPageDots();
      } else {
        state.activePageId = targetID;
        switchView("deck");
        renderDeck();
      }
    };

    $("btn-rule-go").onclick = applySwitch;
    $("btn-rule-stay").onclick = () => { clearInterval(ruleCountdownTimer); banner.hidden = true; };
    $("btn-rule-dismiss").onclick = () => {
      clearInterval(ruleCountdownTimer);
      banner.hidden = true;
      rulesPausedUntil = Date.now() + 600 * 1000;
    };

    ruleCountdownTimer = setInterval(() => {
      secs--;
      if (secs <= 0) {
        applySwitch();
        return;
      }
      $("rule-banner-text").textContent = `${label}: switching in ${secs}s`;
    }, 1000);
  }

  function evaluateRules() {
    if (!state.config || !Array.isArray(state.config.rules) || Date.now() < rulesPausedUntil) return;
    const sorted = [...state.config.rules].filter((r) => r.enabled).sort((a, b) => (b.priority || 0) - (a.priority || 0));
    const hr = new Date().getHours();
    for (const r of sorted) {
      let matched = false;
      if (r.trigger === "obs_live" && state.obs && (state.obs.streaming || state.obs.recording)) matched = true;
      else if (r.trigger === "media_playing" && state.media && state.media.status === "Playing") matched = true;
      else if (r.trigger === "night" && (hr >= 22 || hr < 7)) matched = true;
      if (matched) {
        proposeRuleSwitch(r.id || r.trigger, r.name || r.trigger, r.target_type || "dashboard", r.target_id);
        return;
      }
    }
  }

  // Pomodoro widget state (25m focus / 5m break)
  const pomo = { running: false, isBreak: false, totalSec: 25 * 60, leftSec: 25 * 60, timer: null };
  function renderPomoUI() {
    const mm = String(Math.floor(pomo.leftSec / 60)).padStart(2, "0");
    const ss = String(pomo.leftSec % 60).padStart(2, "0");
    setBind("pomo-time", `${mm}:${ss}`);
    setBind("pomo-stage", pomo.isBreak ? "BREAK" : "FOCUS");
    const pct = pomo.totalSec > 0 ? pomo.leftSec / pomo.totalSec : 1;
    const dashOffset = (150.8 * (1 - pct)).toFixed(1);
    document.querySelectorAll('[data-bind="pomo-ring"]').forEach((el) => el.setAttribute("stroke-dashoffset", dashOffset));
    document.querySelectorAll('[data-pomo-act="toggle"]').forEach((b) => { b.textContent = pomo.running ? "PAUSE" : "START"; });
  }
  function handlePomoAction(act) {
    if (act === "toggle") {
      pomo.running = !pomo.running;
      clearInterval(pomo.timer);
      if (pomo.running) {
        pomo.timer = setInterval(() => {
          if (pomo.leftSec > 0) {
            pomo.leftSec--;
          } else {
            pomo.isBreak = !pomo.isBreak;
            pomo.totalSec = (pomo.isBreak ? 5 : 25) * 60;
            pomo.leftSec = pomo.totalSec;
            showToast(pomo.isBreak ? "Focus complete: 5m break" : "Break complete: focus");
          }
          renderPomoUI();
        }, 1000);
      }
    } else if (act === "reset") {
      pomo.running = false;
      clearInterval(pomo.timer);
      pomo.leftSec = pomo.totalSec;
    } else if (act === "skip") {
      pomo.isBreak = !pomo.isBreak;
      pomo.totalSec = (pomo.isBreak ? 5 : 25) * 60;
      pomo.leftSec = pomo.totalSec;
    }
    renderPomoUI();
  }

  // Guided Tour (first open)
  const TOUR_STEPS = [
    "Tap any tile to execute an action. Hold repeatable buttons (like Vol+) or hold Lock for Standby.",
    "Double-tap the CPU widget to open detailed hardware metrics and top processes.",
    "Tap PAGES in the dock to see all dashboards, pause context rules, or enter Always-On Display (AOD).",
  ];
  function startTourIfNeeded() {
    const card = $("tour-card");
    if (!card || localStorage.getItem("owd_tour_done") === "1") return;
    let idx = 0;
    const showStep = () => {
      $("tour-step-label").textContent = `TOUR ${idx + 1}/${TOUR_STEPS.length}`;
      $("tour-text").textContent = TOUR_STEPS[idx];
      $("btn-tour-next").textContent = idx === TOUR_STEPS.length - 1 ? "DONE" : "NEXT";
      card.hidden = false;
    };
    $("btn-tour-skip").onclick = () => { localStorage.setItem("owd_tour_done", "1"); card.hidden = true; };
    $("btn-tour-next").onclick = () => {
      idx++;
      if (idx >= TOUR_STEPS.length) {
        localStorage.setItem("owd_tour_done", "1");
        card.hidden = true;
      } else {
        showStep();
      }
    };
    showStep();
  }

  // Demo iframe postMessage bridge (only active in docs/ demo)
  if (window.OMAWEBDECK_DEMO) {
    window.addEventListener("message", (ev) => {
      const act = ev.data && ev.data.demo;
      if (!act || !state.config) return;
      const dashes = state.config.dashboards || [];
      const curIdx = dashes.findIndex((d) => d.id === state.activeDashId);
      if (act === "next-page" && dashes.length) {
        state.activeDashId = dashes[(curIdx + 1) % dashes.length].id;
        switchView("dash");
        renderDashboards();
        renderPageDots();
      } else if (act === "prev-page" && dashes.length) {
        state.activeDashId = dashes[(curIdx - 1 + dashes.length) % dashes.length].id;
        switchView("dash");
        renderDashboards();
        renderPageDots();
      } else if (act === "all-pages") {
        openPagesOverview();
      } else if (act === "toggle-obs-live") {
        sendWS({ type: "obs", mode: "toggle_stream" });
      } else if (act === "cycle-theme") {
        const list = state.presets || ["kanagawa", "tokyo-night", "catppuccin", "gruvbox", "nord", "oled-pure"];
        const cur = (state.config.theme && state.config.theme.mode) || list[0];
        const next = list[(list.indexOf(cur) + 1) % list.length];
        sendWS({ type: "set_theme", mode: next });
        showToast("Theme: " + next);
      }
    });
  }

  setTimeout(() => { renderPageDots(); startTourIfNeeded(); }, 300);

  tryAutoPairFromHash().finally(() => connectWS());
})();
