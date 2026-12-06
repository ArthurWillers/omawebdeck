(() => {
  const $ = (id) => document.getElementById(id);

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

  const CATALOG = [
    { label: "TERMINAL", sub: "Super+Return", icon: "terminal", color: "accent", kind: "shell", command: "xdg-terminal-exec || ghostty || alacritty" },
    { label: "OMARCHY MENU", sub: "Super+Alt+Space", icon: "search", color: "cyan", kind: "hyprctl", command: 'hl.dsp.global("omarchy:menu.root")' },
    { label: "THEMES", sub: "Switcher", icon: "palette", color: "magenta", kind: "shell", command: "omarchy theme switcher" },
    { label: "NEXT WALL", sub: "Omarchy", icon: "image", color: "cyan", kind: "shell", command: "omarchy theme bg next" },
    { label: "NIGHTLIGHT", sub: "Omarchy", icon: "moon", color: "orange", kind: "shell", command: "omarchy-toggle-nightlight" },
    { label: "SCREENSHOT", sub: "Region → Copy", icon: "camera", color: "orange", kind: "shell", command: "omarchy capture screenshot region copy" },
    { label: "LOCK SCREEN", sub: "Omarchy", icon: "lock", color: "yellow", kind: "shell", command: "omarchy-system-lock || loginctl lock-session" },
    { label: "PLAY / PAUSE", sub: "MPRIS", icon: "volume", color: "accent", kind: "media", command: "play-pause" },
    { label: "NEXT TRACK", sub: "MPRIS", icon: "volume", color: "cyan", kind: "media", command: "next" },
    { label: "WORKSPACE 1", sub: "Hyprland", icon: "grid", color: "blue", kind: "workspace", command: "1" },
    { label: "FLOAT WIN", sub: "Hyprland", icon: "layers", color: "blue", kind: "hyprctl", command: 'hl.dsp.window.float({ action = "toggle" })' },
    { label: "FULLSCREEN", sub: "Hyprland", icon: "maximize", color: "accent", kind: "hyprctl", command: 'hl.dsp.window.fullscreen({ mode = "maximized", action = "toggle" })' },
    { label: "CLOSE WIN", sub: "Hyprland", icon: "x", color: "red", kind: "hyprctl", command: "hl.dsp.window.close()" },
    { label: "MIC MUTE", sub: "PipeWire", icon: "mic", color: "red", kind: "audio", command: "toggle-mic" },
    { label: "MUTE OUT", sub: "PipeWire", icon: "volume", color: "yellow", kind: "audio", command: "toggle-sink" },
  ];

  const state = {
    cfg: null,
    pageIdx: 0,
    tileIdx: -1,
  };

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
    const map = { layout: "btn-tab-layout", pair: "btn-tab-pair", json: "btn-tab-json" };
    Object.entries(map).forEach(([k, btnId]) => {
      $(btnId).classList.toggle("chip-accent", k === name);
      $(`tab-${k}`).classList.toggle("active", k === name);
    });
    if (name === "json" && state.cfg) {
      $("cfg-editor").value = JSON.stringify(state.cfg, null, 2);
    }
  }
  $("btn-tab-layout").onclick = () => switchTab("layout");
  $("btn-tab-pair").onclick = () => switchTab("pair");
  $("btn-tab-json").onclick = () => switchTab("json");

  function currentPage() {
    if (!state.cfg || !state.cfg.pages || !state.cfg.pages.length) return null;
    if (state.pageIdx >= state.cfg.pages.length) state.pageIdx = 0;
    return state.cfg.pages[state.pageIdx];
  }

  function renderCatalog() {
    const el = $("ed-catalog");
    el.innerHTML = "";
    for (const item of CATALOG) {
      const b = document.createElement("button");
      b.className = "cat-item";
      b.innerHTML = `<span>${ICONS[item.icon] || "▪"} ${item.label}</span><small>+ ADD</small>`;
      b.onclick = () => {
        const p = currentPage();
        if (!p) return;
        p.buttons = p.buttons || [];
        p.buttons.push({
          id: `btn_${Date.now().toString(36)}`,
          label: item.label,
          sub: item.sub,
          icon: item.icon,
          color: item.color,
          kind: item.kind,
          command: item.command,
          span: 1,
        });
        state.tileIdx = p.buttons.length - 1;
        renderEditor();
      };
      el.appendChild(b);
    }
  }

  function renderEditor() {
    if (!state.cfg) return;
    const pages = state.cfg.pages || [];

    // Page list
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

    $("ed-page-title").value = page.title || "";
    $("ed-page-cols").value = String(page.columns || 4);
    $("ed-page-meta").textContent = `${page.title || page.id} · ${page.columns || 4} cols`;

    // Grid preview
    const grid = $("ed-grid");
    grid.style.setProperty("--cols", String(page.columns || 4));
    grid.innerHTML = "";

    (page.buttons || []).forEach((btn, idx) => {
      const el = document.createElement("button");
      el.className = "tile" + (idx === state.tileIdx ? " ed-selected" : "");
      if (btn.color) el.style.setProperty("--tile-color", `var(--${btn.color}, var(--accent))`);
      if (btn.span && btn.span > 1) el.style.gridColumn = `span ${btn.span}`;
      el.innerHTML = `
        <div class="tile-top">
          <span class="tile-icon">${ICONS[btn.icon] || "▪"}</span>
          <span class="tile-sub">${btn.kind || ""}</span>
        </div>
        <div>
          <div class="tile-label">${btn.label || "UNTITLED"}</div>
          ${btn.sub ? `<div class="tile-sub">${btn.sub}</div>` : ""}
        </div>
      `;
      el.onclick = () => {
        state.tileIdx = idx;
        renderEditor();
      };
      grid.appendChild(el);
    });

    // Inspector
    const tile = page.buttons && page.buttons[state.tileIdx];
    $("ed-no-sel").hidden = !!tile;
    $("ed-inspector-form").hidden = !tile;
    if (tile) {
      $("ins-label").value = tile.label || "";
      $("ins-sub").value = tile.sub || "";
      $("ins-icon").value = tile.icon || "terminal";
      $("ins-color").value = tile.color || "accent";
      $("ins-kind").value = tile.kind || "shell";
      $("ins-span").value = String(tile.span || 1);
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
      t.kind = $("ins-kind").value;
      t.span = Number($("ins-span").value) || 1;
      t.command = $("ins-cmd").value;
      renderEditor();
    };
    ["ins-label", "ins-sub", "ins-icon", "ins-color", "ins-kind", "ins-span", "ins-cmd"].forEach((id) => {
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

    $("btn-add-page").onclick = () => {
      state.cfg.pages.push({
        id: `page_${Date.now().toString(36)}`,
        title: `PAGE ${state.cfg.pages.length + 1}`,
        columns: 4,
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
        span: 1,
      });
      state.tileIdx = p.buttons.length - 1;
      renderEditor();
    };
    $("btn-tile-left").onclick = () => {
      const p = currentPage();
      if (!p || state.tileIdx <= 0) return;
      const arr = p.buttons;
      [arr[state.tileIdx - 1], arr[state.tileIdx]] = [arr[state.tileIdx], arr[state.tileIdx - 1]];
      state.tileIdx--;
      renderEditor();
    };
    $("btn-tile-right").onclick = () => {
      const p = currentPage();
      if (!p || state.tileIdx < 0 || state.tileIdx >= p.buttons.length - 1) return;
      const arr = p.buttons;
      [arr[state.tileIdx + 1], arr[state.tileIdx]] = [arr[state.tileIdx], arr[state.tileIdx + 1]];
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
  }

  async function saveConfig(cfgObj, statusEl) {
    try {
      const resp = await fetch("/api/config", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(cfgObj),
      });
      if (!resp.ok) throw new Error(await resp.text());
      statusEl.textContent = "Saved to config.toml and pushed live to connected phones.";
      await loadAll();
    } catch (err) {
      statusEl.textContent = "Error: " + (err.message || err);
    }
  }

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

  async function loadAll() {
    const [infoResp, cfgResp] = await Promise.all([
      fetch("/api/info"),
      fetch("/api/config"),
    ]);
    const info = await infoResp.json();
    const cfg = await cfgResp.json();

    state.cfg = cfg;
    applyTheme(info.theme);
    $("setup-theme-badge").textContent = `THEME: ${(info.theme.name || "").toUpperCase()} (${info.theme.source})`;
    $("setup-omarchy-badge").textContent = `OMARCHY: ${info.omarchy_detected ? "DETECTED" : "PRESET MODE"}`;
    $("url-http").textContent = info.http_helper_url;
    $("url-https").textContent = info.https_url;
    $("all-ips").textContent = `Detected IPs: ${(info.local_ips || []).join(", ")}`;
    $("cfg-path").textContent = info.config_path;

    const cam = info.webcam;
    $("v4l2-diag").innerHTML = cam.device_ready
      ? `<b>v4l2loopback:</b> READY on <code>${cam.device}</code>`
      : `<b>v4l2loopback:</b> NOT LOADED<br>${cam.setup_hint || ""}`;

    const obsUrl = `http://127.0.0.1:${(cfg.server && cfg.server.http_helper_port) || 8442}/cam-receiver`;
    $("url-obs").textContent = obsUrl;
    $("btn-copy-obs").onclick = () => {
      navigator.clipboard.writeText(obsUrl).then(() => {
        $("btn-copy-obs").textContent = "COPIED!";
        setTimeout(() => { $("btn-copy-obs").textContent = "COPY OBS URL"; }, 1500);
      });
    };

    $("cfg-editor").value = JSON.stringify(cfg, null, 2);
    renderCatalog();
    renderEditor();
  }

  bindInspector();
  loadAll();
})();
