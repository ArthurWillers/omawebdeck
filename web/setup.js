(() => {
  const $ = (id) => document.getElementById(id);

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
  };

  function svgIcon(name, size = 14) {
    const inner = SVG_PATHS[name] || SVG_PATHS.grid;
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square" stroke-linejoin="miter" aria-hidden="true">${inner}</svg>`;
  }

  const CATALOG = [
    { label: "LOCK SCREEN", sub: "Omarchy", icon: "lock", color: "yellow", kind: "shell", command: "omarchy-system-lock || loginctl lock-session" },
    { label: "NIGHTLIGHT", sub: "Omarchy", icon: "moon", color: "orange", kind: "shell", command: "omarchy-toggle-nightlight" },
    { label: "IDLE LOCK", sub: "Omarchy", icon: "coffee", color: "green", kind: "shell", command: "omarchy-toggle-idle" },
    { label: "WORKSPACE 1", sub: "Hyprland", icon: "grid", color: "blue", kind: "workspace", command: "1" },
    { label: "FLOAT WIN", sub: "Hyprland", icon: "layers", color: "blue", kind: "hyprctl", command: 'hl.dsp.window.float({ action = "toggle" })' },
    { label: "FULLSCREEN", sub: "Hyprland", icon: "maximize", color: "accent", kind: "hyprctl", command: 'hl.dsp.window.fullscreen({ mode = "maximized", action = "toggle" })' },
    { label: "CLOSE WIN", sub: "Hyprland", icon: "x", color: "red", kind: "hyprctl", command: "hl.dsp.window.close()" },
    { label: "MIC MUTE", sub: "PipeWire", icon: "mic", color: "red", kind: "audio", command: "toggle-mic" },
    { label: "MUTE OUT", sub: "PipeWire", icon: "volume", color: "yellow", kind: "audio", command: "toggle-sink" },
  ];

  const WIDGET_CATALOG = [
    { type: "summary", label: "STATUS SUMMARY", desc: "1-line context bar", w: 12, h: 1 },
    { type: "cpu", label: "CPU LOAD", desc: "Sparkline + Temp" },
    { type: "ram", label: "MEMORY & DISK", desc: "Sparkline + Disk bar" },
    { type: "net", label: "NETWORK", desc: "RX/TX Sparkline" },
    { type: "gpu", label: "GPU & POWER", desc: "dGPU / Battery" },
    { type: "procs", label: "TOP PROCESSES", desc: "CPU / MEM list" },
    { type: "disks", label: "STORAGE DISKS", desc: "Disk usage + bar" },
    { type: "host", label: "HOST & OBS", desc: "Kernel / Uptime / OBS" },
    { type: "clock", label: "DESK CLOCK", desc: "Large clock + date" },
    { type: "pomodoro", label: "FOCUS TIMER", desc: "Pomodoro ring + ctrls" },
    { type: "phone_battery", label: "PHONE BATTERY", desc: "iPhone % + charging" },
    { type: "media", label: "NOW PLAYING", desc: "MPRIS Player" },
    { type: "deck_quick", label: "QUICK DECK", desc: "Buttons + Volume", w: 2, h: 2 },
    { type: "obs_controls", label: "OBS CONTROLS", desc: "VCam / Rec / Stream" },
    { type: "obs_scenes", label: "OBS SCENES", desc: "Scene switcher" },
    { type: "discord_voice", label: "DISCORD VOICE", desc: "Voice call + mute" },
  ];

  const PAGE_TEMPLATES = {
    streaming: {
      id: "streaming", title: "STREAMING", columns: 12, rows: 6,
      widgets: [
        { type: "summary", x: 1, y: 1, w: 12, h: 1 },
        { type: "obs_controls", x: 1, y: 2, w: 5, h: 5 },
        { type: "obs_scenes", x: 6, y: 2, w: 4, h: 3 },
        { type: "discord_voice", x: 10, y: 2, w: 3, h: 3 },
        { type: "media", x: 6, y: 5, w: 7, h: 2 },
      ],
    },
    meeting: {
      id: "meeting", title: "MEETING", columns: 12, rows: 6,
      widgets: [
        { type: "summary", x: 1, y: 1, w: 12, h: 1 },
        { type: "discord_voice", x: 1, y: 2, w: 6, h: 3 },
        { type: "deck_quick", deck_id: "deck", x: 7, y: 2, w: 6, h: 5 },
        { type: "clock", x: 1, y: 5, w: 6, h: 2 },
      ],
    },
    focus: {
      id: "focus", title: "FOCUS", columns: 12, rows: 6,
      widgets: [
        { type: "pomodoro", x: 1, y: 1, w: 6, h: 4 },
        { type: "media", x: 7, y: 1, w: 6, h: 4 },
        { type: "clock", x: 1, y: 5, w: 6, h: 2 },
        { type: "cpu", x: 7, y: 5, w: 6, h: 2 },
      ],
    },
    night: {
      id: "night", title: "NIGHT", columns: 12, rows: 6,
      widgets: [
        { type: "clock", x: 1, y: 1, w: 8, h: 4 },
        { type: "phone_battery", x: 9, y: 1, w: 4, h: 4 },
        { type: "summary", x: 1, y: 5, w: 12, h: 2 },
      ],
    },
  };

  const state = {
    cfg: null,
    origJSON: "",
    dirty: false,
    portrait: false,
    dashIdx: 0,
    widgetIdx: -1,
    pageIdx: 0,
    tileIdx: -1,
  };

  function markDirty(isDirty = true) {
    state.dirty = isDirty;
    if ($("btn-save-dash")) $("btn-save-dash").disabled = !isDirty;
    if ($("btn-revert-dash")) $("btn-revert-dash").disabled = !isDirty;
  }

  function applyTheme(pal) {
    if (!pal) return;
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
  }

  function switchTab(name) {
    const map = {
      dash: "btn-tab-dash",
      layout: "btn-tab-layout",
      theme: "btn-tab-theme",
      pair: "btn-tab-pair",
      json: "btn-tab-json",
    };
    Object.entries(map).forEach(([k, btnId]) => {
      $(btnId).classList.toggle("chip-accent", k === name);
      $(`tab-${k}`).classList.toggle("active", k === name);
    });
    if (name === "json" && state.cfg) {
      $("cfg-editor").value = JSON.stringify(state.cfg, null, 2);
    }
  }
  $("btn-tab-dash").onclick = () => switchTab("dash");
  $("btn-tab-layout").onclick = () => switchTab("layout");
  $("btn-tab-theme").onclick = () => switchTab("theme");
  $("btn-tab-pair").onclick = () => switchTab("pair");
  $("btn-tab-json").onclick = () => switchTab("json");

  function arrayMove(arr, from, to) {
    if (from === to || from < 0 || to < 0 || from >= arr.length || to >= arr.length) return;
    const [item] = arr.splice(from, 1);
    arr.splice(to, 0, item);
  }

  function itemW(it) { return it.w || it.span || 1; }
  function itemH(it) { return it.h || it.rows || 1; }

  function applyPlacement(el, it) {
    const w = itemW(it);
    const h = itemH(it);
    if (it.x > 0) el.style.gridColumn = `${it.x} / span ${w}`;
    else if (w > 1) el.style.gridColumn = `span ${w}`;
    if (it.y > 0) el.style.gridRow = `${it.y} / span ${h}`;
    else if (h > 1) el.style.gridRow = `span ${h}`;
  }

  function pointToCell(gridEl, cols, rows, clientX, clientY) {
    const rect = gridEl.getBoundingClientRect();
    const rx = Math.max(0, Math.min(0.999, (clientX - rect.left) / rect.width));
    const ry = Math.max(0, Math.min(0.999, (clientY - rect.top) / rect.height));
    return {
      x: Math.floor(rx * cols) + 1,
      y: Math.floor(ry * rows) + 1,
    };
  }

  // Convert an auto-flow container to explicit freeform (x, y, w, h) on targetCols x targetRows
  function convertToFreeform(container, items, targetCols, targetRows) {
    const oldCols = container.columns || 3;
    const oldRows = container.rows || Math.max(2, Math.ceil(items.length / oldCols));
    const scaleX = targetCols / oldCols;
    const scaleY = targetRows / oldRows;

    let curX = 1;
    let curY = 1;
    for (const it of items) {
      const ow = itemW(it);
      const oh = itemH(it);
      let ox = it.x > 0 ? it.x : curX;
      let oy = it.y > 0 ? it.y : curY;
      if (it.x <= 0) {
        if (curX + ow - 1 > oldCols) { curX = 1; curY++; ox = 1; oy = curY; }
        curX += ow;
      }
      it.x = Math.max(1, Math.min(targetCols, Math.round((ox - 1) * scaleX) + 1));
      it.y = Math.max(1, Math.min(targetRows, Math.round((oy - 1) * scaleY) + 1));
      it.w = Math.max(1, Math.min(targetCols - it.x + 1, Math.round(ow * scaleX)));
      it.h = Math.max(1, Math.min(targetRows - it.y + 1, Math.round(oh * scaleY)));
      delete it.span;
      if ("rows" in it) delete it.rows;
    }
    container.columns = targetCols;
    container.rows = targetRows;
  }

  // Attach interactive corner resize handle + pointer drag-to-move for freeform grids
  function attachCanvasInteractions(el, gridEl, cols, rows, items, idx, onSelect, onRender) {
    const it = items[idx];

    // Corner resize handle (snap to grid cells live)
    const handle = document.createElement("div");
    handle.className = "resize-handle";
    handle.title = "Drag to resize";
    handle.addEventListener("pointerdown", (e) => {
      e.stopPropagation();
      e.preventDefault();
      onSelect(idx);
      const rect = gridEl.getBoundingClientRect();
      const cellW = rect.width / cols;
      const cellH = rect.height / rows;
      const startX = e.clientX;
      const startY = e.clientY;
      const startW = itemW(it);
      const startH = itemH(it);

      handle.setPointerCapture(e.pointerId);
      const onMove = (ev) => {
        const dw = Math.round((ev.clientX - startX) / cellW);
        const dh = Math.round((ev.clientY - startY) / cellH);
        const maxW = it.x > 0 ? (cols - it.x + 1) : cols;
        const maxH = it.y > 0 ? (rows - it.y + 1) : rows;
        it.w = Math.max(1, Math.min(maxW, startW + dw));
        it.h = Math.max(1, Math.min(maxH, startH + dh));
        delete it.span;
        applyPlacement(el, it);
      };
      const onUp = () => {
        handle.removeEventListener("pointermove", onMove);
        handle.removeEventListener("pointerup", onUp);
        handle.removeEventListener("pointercancel", onUp);
        onRender();
      };
      handle.addEventListener("pointermove", onMove);
      handle.addEventListener("pointerup", onUp);
      handle.addEventListener("pointercancel", onUp);
    });
    el.appendChild(handle);
  }

  // =====================================================================
  // DASHBOARD EDITOR
  // =====================================================================
  function currentDash() {
    if (!state.cfg) return null;
    state.cfg.dashboards = state.cfg.dashboards || [];
    if (!state.cfg.dashboards.length) return null;
    if (state.dashIdx >= state.cfg.dashboards.length) state.dashIdx = 0;
    return state.cfg.dashboards[state.dashIdx];
  }

  function renderWidgetCatalog() {
    const el = $("ed-widget-catalog");
    el.innerHTML = "";
    const q = ($("ed-widget-search") ? $("ed-widget-search").value : "").trim().toLowerCase();
    WIDGET_CATALOG.forEach((item, catIdx) => {
      if (q && !item.label.toLowerCase().includes(q) && !item.type.toLowerCase().includes(q) && !(item.desc || "").toLowerCase().includes(q)) {
        return;
      }
      const b = document.createElement("button");
      b.className = "cat-item";
      b.draggable = true;
      b.innerHTML = `<span>${item.label}</span><small>+ ADD</small>`;
      b.ondragstart = (e) => {
        e.dataTransfer.setData("text/plain", JSON.stringify({ kind: "new_widget", catIdx }));
      };
      b.onclick = () => addWidgetFromCatalog(item);
      el.appendChild(b);
    });
  }
  if ($("ed-widget-search")) {
    $("ed-widget-search").oninput = renderWidgetCatalog;
  }

  function addWidgetFromCatalog(item, pos) {
    const d = currentDash();
    if (!d) return;
    d.widgets = d.widgets || [];
    const w = { type: item.type, w: item.w || 1, h: item.h || 1 };
    if (pos) {
      w.x = pos.x;
      w.y = pos.y;
    }
    if (item.type === "deck_quick" && state.cfg.pages && state.cfg.pages.length) {
      w.deck_id = state.cfg.pages[0].id;
    }
    d.widgets.push(w);
    state.widgetIdx = d.widgets.length - 1;
    renderDashEditor();
  }

  function renderDashEditor() {
    if (!state.cfg) return;
    if (state.origJSON) markDirty(JSON.stringify(state.cfg) !== state.origJSON);
    const dashes = state.cfg.dashboards || [];
    const list = $("ed-dashes");
    list.innerHTML = "";
    dashes.forEach((d, idx) => {
      const b = document.createElement("button");
      b.className = "ed-page-btn" + (idx === state.dashIdx ? " active" : "");
      b.textContent = `${idx + 1}. ${d.title || d.id} (${(d.widgets || []).length})`;
      b.onclick = () => {
        state.dashIdx = idx;
        state.widgetIdx = -1;
        renderDashEditor();
      };
      list.appendChild(b);
    });

    const dash = currentDash();
    const grid = $("ed-dash-grid");
    grid.innerHTML = "";
    if (!dash) return;

    const cols = dash.columns || 3;
    const rows = dash.rows || 2;
    $("ed-dash-title").value = dash.title || "";
    $("ed-dash-cols").value = String(cols);
    $("ed-dash-rows").value = String(rows);
    $("ed-dash-meta").textContent = `${dash.title || dash.id} · ${cols}×${rows}`;
    grid.style.setProperty("--canvas-cols", String(cols));
    grid.style.setProperty("--canvas-rows", String(rows));

    grid.ondragover = (e) => e.preventDefault();
    grid.ondrop = (e) => {
      e.preventDefault();
      let payload;
      try { payload = JSON.parse(e.dataTransfer.getData("text/plain")); } catch { return; }
      const cell = pointToCell(grid, cols, rows, e.clientX, e.clientY);
      if (payload.kind === "new_widget") {
        addWidgetFromCatalog(WIDGET_CATALOG[payload.catIdx], cell);
      } else if (payload.kind === "move_widget") {
        const w = dash.widgets[payload.idx];
        if (!w) return;
        w.x = Math.min(cell.x, cols - itemW(w) + 1);
        w.y = Math.min(cell.y, rows - itemH(w) + 1);
        state.widgetIdx = payload.idx;
        renderDashEditor();
      }
    };

    (dash.widgets || []).forEach((w, idx) => {
      const el = document.createElement("div");
      el.className = "widget ed-item" + (idx === state.widgetIdx ? " ed-selected" : "");
      el.draggable = true;
      applyPlacement(el, w);

      const meta = WIDGET_CATALOG.find((c) => c.type === w.type);
      el.innerHTML = `
        <div class="w-head">
          <span class="w-title">${w.title || (meta ? meta.label : w.type.toUpperCase())}</span>
          <span class="w-sub">${itemW(w)}×${itemH(w)}</span>
        </div>
        <div class="w-foot">
          <span>${w.type}${w.deck_id ? " → " + w.deck_id : ""}</span>
          <span>${w.x > 0 ? `@${w.x},${w.y}` : "auto"}</span>
        </div>`;

      el.onclick = () => {
        state.widgetIdx = idx;
        renderDashEditor();
      };
      el.ondragstart = (e) => {
        e.stopPropagation();
        e.dataTransfer.setData("text/plain", JSON.stringify({ kind: "move_widget", idx }));
      };
      attachCanvasInteractions(el, grid, cols, rows, dash.widgets, idx, (i) => { state.widgetIdx = i; }, renderDashEditor);
      grid.appendChild(el);
    });

    const w = dash.widgets && dash.widgets[state.widgetIdx];
    $("ed-w-no-sel").hidden = !!w;
    $("ed-w-form").hidden = !w;
    if (w) {
      $("ins-w-type").value = w.type || "";
      $("ins-w-title").value = w.title || "";
      $("ins-w-x").value = String(w.x || 0);
      $("ins-w-y").value = String(w.y || 0);
      $("ins-w-w").value = String(itemW(w));
      $("ins-w-h").value = String(itemH(w));

      const isQuick = w.type === "deck_quick";
      $("ins-w-deck-wrap").hidden = !isQuick;
      if (isQuick) {
        const sel = $("ins-w-deck");
        sel.innerHTML = "";
        for (const p of state.cfg.pages || []) {
          const opt = document.createElement("option");
          opt.value = p.id;
          opt.textContent = p.title || p.id;
          sel.appendChild(opt);
        }
        sel.value = w.deck_id || (state.cfg.pages[0] ? state.cfg.pages[0].id : "");
      }
    }
  }

  function bindDashInspector() {
    const updateW = () => {
      const d = currentDash();
      if (!d || !d.widgets || !d.widgets[state.widgetIdx]) return;
      const w = d.widgets[state.widgetIdx];
      w.title = $("ins-w-title").value;
      w.x = Math.max(0, Number($("ins-w-x").value) || 0);
      w.y = Math.max(0, Number($("ins-w-y").value) || 0);
      w.w = Math.max(1, Number($("ins-w-w").value) || 1);
      w.h = Math.max(1, Number($("ins-w-h").value) || 1);
      delete w.span;
      delete w.rows;
      if (w.type === "deck_quick") w.deck_id = $("ins-w-deck").value;
      renderDashEditor();
    };
    ["ins-w-title", "ins-w-x", "ins-w-y", "ins-w-w", "ins-w-h", "ins-w-deck"].forEach((id) => {
      $(id).addEventListener("input", updateW);
      $(id).addEventListener("change", updateW);
    });
    $("ed-dash-title").addEventListener("input", () => {
      const d = currentDash();
      if (!d) return;
      d.title = $("ed-dash-title").value;
      renderDashEditor();
    });
    $("ed-dash-cols").addEventListener("change", () => {
      const d = currentDash();
      if (!d) return;
      d.columns = Number($("ed-dash-cols").value) || 3;
      renderDashEditor();
    });
    $("ed-dash-rows").addEventListener("change", () => {
      const d = currentDash();
      if (!d) return;
      d.rows = Number($("ed-dash-rows").value) || 2;
      renderDashEditor();
    });
    $("btn-dash-freeform").onclick = () => {
      const d = currentDash();
      if (!d) return;
      convertToFreeform(d, d.widgets || [], 12, 6);
      renderDashEditor();
    };
    $("btn-add-dash").onclick = () => {
      state.cfg.dashboards = state.cfg.dashboards || [];
      state.cfg.dashboards.push({
        id: `dash_${Date.now().toString(36)}`,
        title: `DASH ${state.cfg.dashboards.length + 1}`,
        columns: 12,
        rows: 6,
        widgets: [
          { type: "cpu", x: 1, y: 1, w: 4, h: 3 },
          { type: "ram", x: 5, y: 1, w: 4, h: 3 },
          { type: "net", x: 9, y: 1, w: 4, h: 3 },
        ],
      });
      state.dashIdx = state.cfg.dashboards.length - 1;
      state.widgetIdx = -1;
      renderDashEditor();
    };
    $("btn-del-dash").onclick = () => {
      if (!state.cfg.dashboards || state.cfg.dashboards.length <= 1) return;
      state.cfg.dashboards.splice(state.dashIdx, 1);
      state.dashIdx = Math.max(0, state.dashIdx - 1);
      state.widgetIdx = -1;
      renderDashEditor();
    };
    $("btn-w-left").onclick = () => {
      const d = currentDash();
      if (!d || state.widgetIdx <= 0) return;
      arrayMove(d.widgets, state.widgetIdx, state.widgetIdx - 1);
      state.widgetIdx--;
      renderDashEditor();
    };
    $("btn-w-right").onclick = () => {
      const d = currentDash();
      if (!d || state.widgetIdx < 0 || state.widgetIdx >= d.widgets.length - 1) return;
      arrayMove(d.widgets, state.widgetIdx, state.widgetIdx + 1);
      state.widgetIdx++;
      renderDashEditor();
    };
    $("btn-w-del").onclick = () => {
      const d = currentDash();
      if (!d || state.widgetIdx < 0) return;
      d.widgets.splice(state.widgetIdx, 1);
      state.widgetIdx = -1;
      markDirty(true);
      renderDashEditor();
    };
    if ($("btn-w-dup")) {
      $("btn-w-dup").onclick = () => {
        const d = currentDash();
        if (!d || state.widgetIdx < 0) return;
        const copy = JSON.parse(JSON.stringify(d.widgets[state.widgetIdx]));
        d.widgets.push(copy);
        state.widgetIdx = d.widgets.length - 1;
        markDirty(true);
        renderDashEditor();
      };
    }
    if ($("btn-add-dash-template")) {
      $("btn-add-dash-template").onclick = () => {
        const key = $("ed-dash-template").value;
        const tpl = PAGE_TEMPLATES[key];
        if (!tpl || !state.cfg) return;
        const copy = JSON.parse(JSON.stringify(tpl));
        copy.id = key + "_" + Date.now().toString(36).slice(-3);
        state.cfg.dashboards.push(copy);
        state.dashIdx = state.cfg.dashboards.length - 1;
        state.widgetIdx = -1;
        markDirty(true);
        renderDashEditor();
      };
    }
    if ($("btn-dash-orient")) {
      $("btn-dash-orient").onclick = () => {
        state.portrait = !state.portrait;
        $("btn-dash-orient").textContent = state.portrait ? "PORTRAIT" : "LANDSCAPE";
        const frame = document.querySelector(".phone-frame");
        if (frame) frame.style.maxWidth = state.portrait ? "420px" : "";
      };
    }
    if ($("btn-revert-dash")) {
      $("btn-revert-dash").onclick = () => {
        if (!state.origJSON) return;
        state.cfg = JSON.parse(state.origJSON);
        state.widgetIdx = -1;
        markDirty(false);
        renderDashEditor();
        renderEditor();
      };
    }
    document.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (state.dirty && state.cfg) saveConfig(state.cfg, $("ed-dash-status"));
      }
    });
  }

  // =====================================================================
  // DECK EDITOR (Drag & Drop + Resize)
  // =====================================================================
  function currentPage() {
    if (!state.cfg || !state.cfg.pages || !state.cfg.pages.length) return null;
    if (state.pageIdx >= state.cfg.pages.length) state.pageIdx = 0;
    return state.cfg.pages[state.pageIdx];
  }

  function addCatalogTile(item, pos) {
    const p = currentPage();
    if (!p) return;
    p.buttons = p.buttons || [];
    const btn = {
      id: `btn_${Date.now().toString(36)}`,
      label: item.label,
      sub: item.sub,
      icon: item.icon,
      color: item.color,
      kind: item.kind,
      command: item.command,
      w: 1,
      h: 1,
    };
    if (pos) {
      btn.x = pos.x;
      btn.y = pos.y;
    }
    p.buttons.push(btn);
    state.tileIdx = p.buttons.length - 1;
    renderEditor();
  }

  function renderCatalog() {
    const el = $("ed-catalog");
    el.innerHTML = "";
    CATALOG.forEach((item, catIdx) => {
      const b = document.createElement("button");
      b.className = "cat-item";
      b.draggable = true;
      b.innerHTML = `<span style="display:inline-flex;align-items:center;gap:6px;">${svgIcon(item.icon, 13)} ${item.label}</span><small>+ ADD</small>`;
      b.ondragstart = (e) => {
        e.dataTransfer.setData("text/plain", JSON.stringify({ kind: "new_tile", catIdx }));
      };
      b.onclick = () => addCatalogTile(item);
      el.appendChild(b);
    });
  }

  function renderEditor() {
    if (!state.cfg) return;
    const pages = state.cfg.pages || [];

    const list = $("ed-pages");
    list.innerHTML = "";
    pages.forEach((p, idx) => {
      const b = document.createElement("button");
      b.className = "ed-page-btn" + (idx === state.pageIdx ? " active" : "");
      b.textContent = `${idx + 1}. ${p.title || p.id} (${(p.buttons || []).length})`;
      b.onclick = () => {
        state.pageIdx = idx;
        state.tileIdx = -1;
        renderEditor();
      };
      list.appendChild(b);
    });

    const page = currentPage();
    if (!page) return;

    const cols = page.columns || 4;
    const rows = page.rows || Math.max(2, Math.ceil((page.buttons || []).length / cols));
    $("ed-page-title").value = page.title || "";
    $("ed-page-cols").value = String(cols);
    $("ed-page-rows").value = String(rows);
    $("ed-page-meta").textContent = `${page.title || page.id} · ${cols}×${rows}`;

    const grid = $("ed-grid");
    grid.style.setProperty("--canvas-cols", String(cols));
    grid.style.setProperty("--canvas-rows", String(rows));
    grid.innerHTML = "";

    grid.ondragover = (e) => e.preventDefault();
    grid.ondrop = (e) => {
      e.preventDefault();
      let payload;
      try { payload = JSON.parse(e.dataTransfer.getData("text/plain")); } catch { return; }
      const cell = pointToCell(grid, cols, rows, e.clientX, e.clientY);
      if (payload.kind === "new_tile") {
        addCatalogTile(CATALOG[payload.catIdx], cell);
      } else if (payload.kind === "move_tile") {
        const b = page.buttons[payload.idx];
        if (!b) return;
        b.x = Math.min(cell.x, cols - itemW(b) + 1);
        b.y = Math.min(cell.y, rows - itemH(b) + 1);
        state.tileIdx = payload.idx;
        renderEditor();
      }
    };

    (page.buttons || []).forEach((btn, idx) => {
      const el = document.createElement("button");
      el.className = "tile ed-item" + (idx === state.tileIdx ? " ed-selected" : "");
      el.draggable = true;
      if (btn.color) el.style.setProperty("--tile-color", `var(--${btn.color}, var(--accent))`);
      applyPlacement(el, btn);

      el.innerHTML = `
        <div class="tile-top">
          <span class="tile-icon">${svgIcon(btn.icon, 14)}</span>
          <span class="tile-sub">${btn.x > 0 ? `@${btn.x},${btn.y} · ${itemW(btn)}×${itemH(btn)}` : (btn.kind || "")}</span>
        </div>
        <div>
          <div class="tile-label">${btn.label || "UNTITLED"}</div>
          ${btn.sub ? `<div class="tile-sub">${btn.sub}</div>` : ""}
        </div>`;

      el.onclick = () => {
        state.tileIdx = idx;
        renderEditor();
      };
      el.ondragstart = (e) => {
        e.stopPropagation();
        e.dataTransfer.setData("text/plain", JSON.stringify({ kind: "move_tile", idx }));
      };
      attachCanvasInteractions(el, grid, cols, rows, page.buttons, idx, (i) => { state.tileIdx = i; }, renderEditor);
      grid.appendChild(el);
    });

    const tile = page.buttons && page.buttons[state.tileIdx];
    $("ed-no-sel").hidden = !!tile;
    $("ed-inspector-form").hidden = !tile;
    if (tile) {
      $("ins-label").value = tile.label || "";
      $("ins-sub").value = tile.sub || "";
      $("ins-icon").value = tile.icon || "terminal";
      $("ins-color").value = tile.color || "accent";
      $("ins-x").value = String(tile.x || 0);
      $("ins-y").value = String(tile.y || 0);
      $("ins-w").value = String(itemW(tile));
      $("ins-h").value = String(itemH(tile));
      $("ins-kind").value = tile.kind || "shell";
      $("ins-cmd").value = tile.command || "";
    }
  }

  function bindInspector() {
    const updateTile = () => {
      const p = currentPage();
      if (!p || !p.buttons || !p.buttons[state.tileIdx]) return;
      const t = p.buttons[state.tileIdx];
      t.label = $("ins-label").value;
      t.sub = $("ins-sub").value;
      t.icon = $("ins-icon").value;
      t.color = $("ins-color").value;
      t.x = Math.max(0, Number($("ins-x").value) || 0);
      t.y = Math.max(0, Number($("ins-y").value) || 0);
      t.w = Math.max(1, Number($("ins-w").value) || 1);
      t.h = Math.max(1, Number($("ins-h").value) || 1);
      delete t.span;
      t.kind = $("ins-kind").value;
      t.command = $("ins-cmd").value;
      renderEditor();
    };
    ["ins-label", "ins-sub", "ins-icon", "ins-color", "ins-x", "ins-y", "ins-w", "ins-h", "ins-kind", "ins-cmd"].forEach((id) => {
      $(id).addEventListener("input", updateTile);
      $(id).addEventListener("change", updateTile);
    });
    $("ed-page-title").addEventListener("input", () => {
      const p = currentPage();
      if (!p) return;
      p.title = $("ed-page-title").value;
      renderEditor();
    });
    $("ed-page-cols").addEventListener("change", () => {
      const p = currentPage();
      if (!p) return;
      p.columns = Number($("ed-page-cols").value) || 4;
      renderEditor();
    });
    $("ed-page-rows").addEventListener("change", () => {
      const p = currentPage();
      if (!p) return;
      p.rows = Number($("ed-page-rows").value) || 3;
      renderEditor();
    });
    $("btn-page-freeform").onclick = () => {
      const p = currentPage();
      if (!p) return;
      convertToFreeform(p, p.buttons || [], 12, 4);
      renderEditor();
    };
    $("btn-add-page").onclick = () => {
      state.cfg.pages.push({
        id: `page_${Date.now().toString(36)}`,
        title: `PAGE ${state.cfg.pages.length + 1}`,
        columns: 12,
        rows: 4,
        buttons: [],
      });
      state.pageIdx = state.cfg.pages.length - 1;
      state.tileIdx = -1;
      renderEditor();
    };
    $("btn-del-page").onclick = () => {
      if (state.cfg.pages.length <= 1) return;
      state.cfg.pages.splice(state.pageIdx, 1);
      state.pageIdx = Math.max(0, state.pageIdx - 1);
      state.tileIdx = -1;
      renderEditor();
    };
    $("btn-add-tile").onclick = () => {
      const p = currentPage();
      if (!p) return;
      p.buttons.push({
        id: `btn_${Date.now().toString(36)}`,
        label: "NEW ACTION",
        sub: "Custom",
        icon: "terminal",
        color: "accent",
        kind: "shell",
        command: "notify-send OmaWebDeck 'Hello!'",
        w: 1,
        h: 1,
      });
      state.tileIdx = p.buttons.length - 1;
      renderEditor();
    };
    $("btn-tile-left").onclick = () => {
      const p = currentPage();
      if (!p || state.tileIdx <= 0) return;
      arrayMove(p.buttons, state.tileIdx, state.tileIdx - 1);
      state.tileIdx--;
      renderEditor();
    };
    $("btn-tile-right").onclick = () => {
      const p = currentPage();
      if (!p || state.tileIdx < 0 || state.tileIdx >= p.buttons.length - 1) return;
      arrayMove(p.buttons, state.tileIdx, state.tileIdx + 1);
      state.tileIdx++;
      renderEditor();
    };
    $("btn-tile-del").onclick = () => {
      const p = currentPage();
      if (!p || state.tileIdx < 0) return;
      p.buttons.splice(state.tileIdx, 1);
      state.tileIdx = -1;
      renderEditor();
    };
    if ($("btn-tile-test")) {
      $("btn-tile-test").onclick = async () => {
        const p = currentPage();
        if (!p || state.tileIdx < 0) return;
        const b = p.buttons[state.tileIdx];
        const stEl = $("tile-test-status");
        if (!b || !b.id) return;
        try {
          const resp = await apiFetch("/api/config/test-button", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ button_id: b.id }),
          });
          const data = await resp.json();
          stEl.textContent = resp.ok ? `Executed: ${data.label || b.id}` : `Failed: ${data.error || resp.status}`;
        } catch (err) {
          stEl.textContent = "Error: " + (err.message || err);
        }
      };
    }
  }

  function getAuthToken() {
    return localStorage.getItem("owd_token") || "";
  }

  function apiFetch(url, opts = {}) {
    const tok = getAuthToken();
    const headers = Object.assign({}, opts.headers || {});
    if (tok) headers["Authorization"] = "Bearer " + tok;
    return fetch(url, Object.assign({}, opts, { headers }));
  }

  function validateConfigObject(cfgObj) {
    if (!cfgObj || typeof cfgObj !== "object") return "Config must be a JSON object";
    if (!Array.isArray(cfgObj.pages)) return "Config must contain 'pages' array";
    const seenIDs = new Set();
    for (const p of cfgObj.pages) {
      if (!p.id) return "Every page needs an 'id'";
      for (const b of (p.buttons || [])) {
        if (!b.id) return `Button in page '${p.id}' is missing 'id'`;
        if (seenIDs.has(b.id)) return `Duplicate button id: '${b.id}'`;
        seenIDs.add(b.id);
      }
    }
    return null;
  }

  async function saveConfig(cfgObj, statusEl) {
    const errMsg = validateConfigObject(cfgObj);
    if (errMsg) {
      statusEl.textContent = "Validation error: " + errMsg;
      return;
    }
    try {
      const resp = await apiFetch("/api/config", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(cfgObj),
      });
      if (!resp.ok) {
        const txt = await resp.text();
        throw new Error(txt);
      }
      statusEl.textContent = "Saved to config.toml (previous version backed up) and pushed live.";
      await loadAll();
    } catch (err) {
      statusEl.textContent = "Error: " + (err.message || err);
    }
  }

  $("btn-save-dash").onclick = () => saveConfig(state.cfg, $("ed-dash-status"));
  $("btn-save-visual").onclick = () => saveConfig(state.cfg, $("ed-status"));
  $("btn-save-cfg").onclick = () => {
    try {
      const parsed = JSON.parse($("cfg-editor").value);
      saveConfig(parsed, $("cfg-status"));
    } catch (err) {
      $("cfg-status").textContent = "Invalid JSON: " + err.message;
    }
  };
  $("btn-reload-cfg").onclick = () => loadAll();
  if ($("btn-restore-cfg")) {
    $("btn-restore-cfg").onclick = async () => {
      try {
        const resp = await apiFetch("/api/config/restore", { method: "POST" });
        const data = await resp.json();
        if (!resp.ok) throw new Error(data.error || resp.status);
        $("cfg-status").textContent = "Restored previous backup and pushed live.";
        await loadAll();
      } catch (err) {
        $("cfg-status").textContent = "Restore error: " + (err.message || err);
      }
    };
  }

  if ($("btn-setup-pair")) {
    $("btn-setup-pair").onclick = async () => {
      const tok = ($("setup-pair-token").value || "").trim();
      const name = ($("setup-pair-name").value || "").trim() || (/iPhone|iPad/.test(navigator.userAgent) ? "iPhone" : "Browser");
      const stEl = $("setup-pair-status");
      if (!tok) {
        stEl.textContent = "Enter the pairing token or recovery code.";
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
          stEl.textContent = "Error: " + (data.error || resp.status);
          return;
        }
        localStorage.setItem("owd_token", data.token);
        $("setup-pair-token").value = "";
        stEl.textContent = `Paired as "${data.device.name}" (${data.device.id}).`;
        await loadAll();
      } catch (err) {
        stEl.textContent = "Error: " + (err.message || err);
      }
    };
  }

  if ($("btn-revoke-all")) {
    $("btn-revoke-all").onclick = async () => {
      await apiFetch("/api/devices/revoke", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ all: true }),
      });
      await loadDevices();
    };
  }

  async function loadQR(imgEl, target) {
    if (!imgEl) return;
    try {
      const resp = await apiFetch(`/api/qr?target=${target}`);
      if (!resp.ok) return;
      const blob = await resp.blob();
      imgEl.src = URL.createObjectURL(blob);
    } catch {}
  }

  async function loadDevices() {
    const listEl = $("devices-list");
    const sumEl = $("devices-summary");
    if (!listEl) return;
    try {
      const resp = await apiFetch("/api/devices");
      if (!resp.ok) return;
      const data = await resp.json();
      const devs = data.devices || [];
      sumEl.textContent = `${devs.length} paired device(s) · ${data.ws_clients || 0} active WebSocket(s)`;
      if (devs.length === 0) {
        listEl.innerHTML = `<div class="muted-text">No paired devices yet (desktop localhost access is enabled until the first device pairs).</div>`;
        return;
      }
      listEl.innerHTML = "";
      for (const d of devs) {
        const row = document.createElement("div");
        row.className = "panel-head";
        row.style.cssText = "padding:8px 0;border-bottom:1px solid var(--border);";
        const last = d.last_used_at ? new Date(d.last_used_at).toLocaleString() : "--";
        row.innerHTML = `
          <div>
            <b>${d.name}</b> <code style="font-size:11px;">${d.id}</code>${d.id === data.current_device ? ' <span class="chip chip-accent">THIS</span>' : ""}
            <div class="muted-text" style="font-size:11px;">IP: ${d.last_ip || "--"} · Last used: ${last}</div>
          </div>
          <button class="chip-btn" style="border-color:var(--red);color:var(--red);">REVOKE</button>
        `;
        row.querySelector("button").onclick = async () => {
          await apiFetch("/api/devices/revoke", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ id: d.id }),
          });
          await loadDevices();
        };
        listEl.appendChild(row);
      }
    } catch {}
  }

  async function loadAll() {
    if (location.hash && location.hash.startsWith("#pair=")) {
      const tok = decodeURIComponent(location.hash.slice(6)).trim();
      history.replaceState(null, "", location.pathname + location.search);
      if (tok) {
        const name = /iPhone|iPad/.test(navigator.userAgent) ? "iPhone" : "Browser";
        try {
          const r = await fetch("/api/pair", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ token: tok, device_name: name }),
          });
          const d = await r.json();
          if (r.ok && d.token) localStorage.setItem("owd_token", d.token);
        } catch {}
      }
    }
    const [infoResp, cfgResp] = await Promise.all([
      apiFetch("/api/info"),
      apiFetch("/api/config"),
    ]);
    if (infoResp.status === 401 || cfgResp.status === 401) {
      document.querySelectorAll(".setup-tab").forEach((t) => t.classList.remove("active"));
      if ($("tab-pair")) $("tab-pair").classList.add("active");
      if ($("setup-pair-status")) {
        $("setup-pair-status").textContent = "Authorization required: enter the pairing token from your desktop terminal above.";
      }
      return;
    }
    const info = await infoResp.json();
    const cfg = await cfgResp.json();

    state.cfg = cfg;
    state.origJSON = JSON.stringify(cfg);
    markDirty(false);
    const desktopPal = info.desktop_theme || info.theme;
    applyTheme(desktopPal);
    $("setup-theme-badge").textContent = `PHONE: ${(info.theme.name || "").toUpperCase()}${cfg.theme && cfg.theme.oled_black ? " +OLED" : ""}`;
    $("setup-omarchy-badge").textContent = info.omarchy_detected
      ? `PC: ${(desktopPal.name || "").toUpperCase()} (OMARCHY)`
      : "PC: PRESET";
    $("url-http").textContent = info.http_helper_url + "/ca-setup";
    $("url-https").textContent = info.https_url;
    $("all-ips").textContent = `Detected IPs: ${(info.local_ips || []).join(", ")}`;
    if ($("ca-fingerprint")) $("ca-fingerprint").textContent = info.ca_fingerprint || "--";
    $("cfg-path").textContent = info.config_path;
    if ($("btn-restore-cfg")) $("btn-restore-cfg").disabled = !info.has_backup;

    loadQR($("qr-http-img"), "http");
    loadQR($("qr-https-img"), "https");
    loadDevices();

    const cam = info.webcam;
    $("v4l2-diag").innerHTML = cam.device_ready
      ? `<b>v4l2loopback:</b> READY on <code>${cam.device}</code>`
      : `<b>v4l2loopback:</b> NOT LOADED<br>${cam.setup_hint || ""}`;

    const obsUrl = `${info.https_url}/cam-receiver`;
    $("url-obs").textContent = obsUrl;
    if ($("url-battery")) {
      $("url-battery").textContent = `${info.https_url}/api/phone/battery`;
    }
    $("btn-copy-obs").onclick = () => {
      navigator.clipboard.writeText(obsUrl).then(() => {
        $("btn-copy-obs").textContent = "COPIED!";
        setTimeout(() => { $("btn-copy-obs").textContent = "COPY OBS URL"; }, 1500);
      });
    };

    $("cfg-editor").value = JSON.stringify(cfg, null, 2);
    renderThemes(info, cfg);
    renderWidgetCatalog();
    renderDashEditor();
    renderCatalog();
    renderEditor();
  }

  function renderThemes(info, cfg) {
    const mode = ((cfg.theme && cfg.theme.mode) || "auto").toLowerCase();
    const oled = !!(cfg.theme && cfg.theme.oled_black);
    const oledBtn = $("btn-setup-oled");
    oledBtn.textContent = `OLED BLACK: ${oled ? "ON" : "OFF"}`;
    oledBtn.classList.toggle("active", oled);
    oledBtn.onclick = () => {
      cfg.theme.oled_black = !oled;
      saveConfig(cfg, $("setup-theme-desc"));
    };

    const grid = $("setup-theme-grid");
    grid.innerHTML = "";
    const items = [];
    if (info.omarchy_detected) items.push({ id: "auto", label: "AUTO (OMARCHY)" });
    for (const p of info.presets || []) items.push({ id: p, label: p.toUpperCase() });
    for (const it of items) {
      const b = document.createElement("button");
      b.className = "theme-card" + (mode === it.id ? " active" : "");
      b.textContent = it.label;
      b.onclick = () => {
        cfg.theme.mode = it.id;
        saveConfig(cfg, $("setup-theme-desc"));
      };
      grid.appendChild(b);
    }
  }

  bindDashInspector();
  bindInspector();
  loadAll();
})();
