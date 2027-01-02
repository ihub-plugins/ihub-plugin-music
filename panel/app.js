(() => {
  const STRINGS = {
    en: {
      appTitle: "Music",
      navPlaylists: "Playlists",
      navSearch: "Search",
      navRecent: "Recently Played",
      navQueue: "Queue",
      playersLabel: "Players",
      playlistsLabel: "My Playlists",
      refresh: "Refresh",
      connectBtn: "Connect",
      setupTitle: "Connect to Music Assistant",
      authLoginTab: "Username & Password",
      authTokenTab: "Access Token",
      serverUrlLabel: "Server URL",
      usernameLabel: "Username",
      passwordLabel: "Password",
      tokenLabel: "Long-Lived Access Token",
      tokenHint: "Generate in Music Assistant → Settings → Profile → Security.",
      cancel: "Cancel",
      back: "Back",
      playlistEyebrow: "Playlist",
      playAll: "Play All",
      shufflePlay: "Shuffle",
      typeAll: "All",
      typeTrack: "Tracks",
      typePlaylist: "Playlists",
      typeAlbum: "Albums",
      typeArtist: "Artists",
      clearQueue: "Clear Queue",
      idleTitle: "Nothing playing",
      idleSub: "Select a playlist or search music",
      searchPlaceholder: "Search songs, playlists, albums, artists…",
      emptyPlaylists: "No playlists found in Music Assistant.",
      emptyTracks: "This playlist has no tracks yet.",
      emptyRecent: "No recently played items yet.",
      emptyQueue: "The playback queue is empty.",
      emptySearch: "Enter a keyword above to search across Music Assistant.",
      searchIntroTitle: "Search your library",
      searchIntroHint: "Type a song, artist, album or playlist above — or start from your recent music and playlists.",
      recentShort: "Recently Played",
      viewAll: "View all",
      noResults: "No matching results found.",
      playNow: "Play",
      playNext: "Next",
      addQueue: "+Queue",
      connected: "Connected",
      needAuth: "Sign in required",
      detectedServer: "Detected {name} (v{ver}) at {url}. Sign in to continue.",
      enterServer: "Enter your Music Assistant server address and credentials.",
      localTag: "Local",
      remoteTag: "MA",
      playingToast: "Playing: {name}",
      queuedToast: "Added to queue: {name}",
      connectedToast: "Connected to Music Assistant",
      playlistsCount: "{n} playlists",
      tracksCount: "{n} tracks",
      secTracks: "Tracks",
      secPlaylists: "Playlists",
      secAlbums: "Albums",
      secArtists: "Artists",
      accountLabel: "Account",
      localAudioLabel: "Local Audio",
      backToLibrary: "Back to Library",
      testConn: "Test",
      switchCreds: "Switch Account",
      hideCreds: "Hide Form",
      signOut: "Sign Out",
      signedOutToast: "Signed out of Music Assistant",
      testOkToast: "Connection healthy ({n} players)",
      tokenSaved: "Access Token saved",
      localSendspinOk: "Sendspin Lossless Online",
      localReady: "ffplay Ready",
      localUnavailable: "ffplay not found",
      playersOnline: "{online} / {total} online",
      selectDevice: "Output Device",
      statePlaying: "Playing",
      stateIdle: "Idle",
      stateOffline: "Offline",
      switchedDeviceToast: "Output: {name}",
      noDevices: "No playback devices found",
    },
    "zh-CN": {
      appTitle: "音乐",
      navPlaylists: "歌单",
      navSearch: "搜索",
      navRecent: "最近播放",
      navQueue: "播放队列",
      playersLabel: "播放设备",
      playlistsLabel: "我的歌单",
      refresh: "刷新",
      connectBtn: "连接",
      setupTitle: "连接 Music Assistant",
      authLoginTab: "账号密码登录",
      authTokenTab: "Access Token",
      serverUrlLabel: "服务地址",
      usernameLabel: "用户名",
      passwordLabel: "密码",
      tokenLabel: "长期访问令牌 (Long-Lived Access Token)",
      tokenHint: "可在 Music Assistant → 设置 → 个人资料 → 安全 中生成。",
      cancel: "取消",
      back: "返回",
      playlistEyebrow: "歌单",
      playAll: "播放全部",
      shufflePlay: "随机播放",
      typeAll: "全部",
      typeTrack: "歌曲",
      typePlaylist: "歌单",
      typeAlbum: "专辑",
      typeArtist: "歌手",
      clearQueue: "清空队列",
      idleTitle: "暂未播放",
      idleSub: "选择歌单或搜索歌曲开始播放",
      searchPlaceholder: "搜索歌曲、歌单、专辑或歌手…",
      emptyPlaylists: "Music Assistant 中还没有歌单。",
      emptyTracks: "该歌单中暂无曲目。",
      emptyRecent: "暂无最近播放记录。",
      emptyQueue: "当前播放队列为空。",
      emptySearch: "在上方输入关键词，即可跨曲库搜索 Music Assistant。",
      searchIntroTitle: "搜索你的音乐库",
      searchIntroHint: "在上方输入歌曲、歌手、专辑或歌单，也可以从最近播放和歌单直接开始。",
      recentShort: "最近播放",
      viewAll: "查看全部",
      noResults: "没有找到匹配的内容。",
      playNow: "播放",
      playNext: "下一首",
      addQueue: "+队列",
      connected: "已连接",
      needAuth: "待登录认证",
      detectedServer: "已探测到 {name} (v{ver})（{url}），请登录或粘贴令牌。",
      enterServer: "填写 Music Assistant 服务地址与凭据即可接入。",
      localTag: "本机",
      remoteTag: "设备",
      playingToast: "正在播放：{name}",
      queuedToast: "已加入队列：{name}",
      connectedToast: "已连接 Music Assistant",
      playlistsCount: "共 {n} 个歌单",
      tracksCount: "共 {n} 首",
      secTracks: "歌曲",
      secPlaylists: "歌单",
      secAlbums: "专辑",
      secArtists: "歌手",
      accountLabel: "当前账号",
      localAudioLabel: "本机直出",
      backToLibrary: "返回曲库",
      testConn: "检测连接",
      switchCreds: "切换账号",
      hideCreds: "收起表单",
      signOut: "退出登录",
      signedOutToast: "已退出 Music Assistant 登录",
      testOkToast: "连接正常（{n} 台播放器）",
      tokenSaved: "已保存长期令牌",
      localSendspinOk: "Sendspin 无损在线",
      localReady: "ffplay 就绪",
      localUnavailable: "未检测到 ffplay",
      playersOnline: "{online} / {total} 台在线",
      selectDevice: "选择播放设备",
      statePlaying: "播放中",
      stateIdle: "空闲",
      stateOffline: "离线",
      switchedDeviceToast: "已切换播放设备：{name}",
      noDevices: "暂无可用播放设备",
    },
  };

  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const fmt = (sec) => {
    const n = Math.max(0, Math.floor(Number(sec) || 0));
    return `${Math.floor(n / 60)}:${n % 60 < 10 ? "0" : ""}${n % 60}`;
  };

  const state = {
    lang: "zh-CN",
    view: "playlists", // playlists | playlistDetail | search | recent | queue | setup
    authenticated: false,
    serverUrl: "http://192.168.128.115:8095",
    serverName: "",
    serverVersion: "",
    currentUser: "",
    sendspinConnected: false,
    localAvailable: false,
    showReauthForm: false,
    authTab: "login", // login | token
    players: [],
    activeId: "",
    active: null,
    playlists: [],
    openPlaylist: null,
    playlistTracks: [],
    recent: [],
    queue: [],
    searchQuery: "",
    searchType: "all",
    searchResults: null,
    tickElapsed: 0,
    volTimer: null,
    devicePopoverOpen: false,
  };

  function tr(key, vars = {}) {
    const dict = STRINGS[state.lang] || STRINGS.en;
    let out = dict[key] ?? STRINGS.en[key] ?? key;
    for (const [k, v] of Object.entries(vars)) out = out.replaceAll(`{${k}}`, String(v));
    return out;
  }

  function applyI18n() {
    document.querySelectorAll("[data-t]").forEach((el) => {
      el.textContent = tr(el.dataset.t);
    });
    $("globalSearchInput").placeholder = tr("searchPlaceholder");
  }

  function toast(msg, isErr = false) {
    const el = document.createElement("div");
    el.className = "toast" + (isErr ? " err" : "");
    el.textContent = msg;
    $("toasts").appendChild(el);
    setTimeout(() => el.remove(), 2600);
  }

  async function api(method, path, body) {
    const res = await fetch(path, {
      method,
      headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    let data = null;
    try { data = await res.json(); } catch { data = null; }
    if (!res.ok) {
      const msg = (data && (data.error || data.detail)) || `HTTP ${res.status}`;
      throw new Error(msg);
    }
    return data;
  }

  function artHtml(url, fallback = "♪") {
    return url ? `<img src="${esc(url)}" alt="" loading="lazy" />` : `<span>${fallback}</span>`;
  }

  // ---- View Routing ----
  function showView(name) {
    state.view = name;
    document.querySelectorAll(".nav-item").forEach((b) => {
      const target = name === "playlistDetail" ? "playlists" : name;
      b.classList.toggle("active", b.dataset.view === target);
    });
    $("setupStage").hidden = name !== "setup";
    $("viewPlaylists").hidden = name !== "playlists";
    $("viewPlaylistDetail").hidden = name !== "playlistDetail";
    $("viewSearch").hidden = name !== "search";
    $("viewRecent").hidden = name !== "recent";
    $("viewQueue").hidden = name !== "queue";
  }

  // ---- Renderers ----
  function renderConnection() {
    const el = $("connStatus");
    if (state.authenticated) {
      el.textContent = tr("connected");
      el.className = "brand-sub ok";
      $("connectBannerBtn").hidden = true;
    } else {
      el.textContent = tr("needAuth");
      el.className = "brand-sub warn";
      $("connectBannerBtn").hidden = false;
    }

    // Connected summary vs Login form inside Setup Card
    const authed = state.authenticated;
    $("connSummary").hidden = !authed;
    $("setupUnauthHead").hidden = authed;
    $("setupAuthBox").hidden = authed && !state.showReauthForm;
    $("setupAuthBox").classList.toggle("divided", authed);
    $("setupCancelBtn").hidden = !authed;

    const pill = $("setupConnPill");
    if (authed) {
      pill.hidden = false;
      pill.className = "conn-pill ok";
      pill.textContent = tr("connected");
      $("connServerTitle").textContent = state.serverName || "Music Assistant";
      $("connServerVer").textContent = state.serverVersion ? `v${state.serverVersion}` : "";
      $("connUrlVal").textContent = state.serverUrl || "—";
      $("connUserVal").textContent = state.currentUser || tr("tokenSaved");
      $("connLocalVal").textContent = state.sendspinConnected
        ? tr("localSendspinOk")
        : (state.localAvailable ? tr("localReady") : tr("localUnavailable"));
      const online = state.players.filter((p) => p.available).length;
      $("connPlayersVal").textContent = tr("playersOnline", { online, total: state.players.length });
      $("connToggleFormBtn").textContent = state.showReauthForm ? tr("hideCreds") : tr("switchCreds");
    } else {
      pill.hidden = true;
    }

    if (state.serverName) {
      $("setupDetected").textContent = tr("detectedServer", {
        name: state.serverName,
        ver: state.serverVersion || "2.x",
        url: state.serverUrl,
      });
    } else {
      $("setupDetected").textContent = tr("enterServer");
    }
  }

  function renderPlayers() {
    const sel = $("playerSelect");
    sel.setAttribute("aria-label", tr("playersLabel"));
    if (!state.players.length) {
      sel.disabled = true;
      sel.innerHTML = `<option value="">${esc(tr("noDevices"))}</option>`;
    } else {
      sel.disabled = false;
      sel.innerHTML = state.players.map((p) => {
        const active = p.player_id === state.activeId;
        const tag = p.kind === "local" ? tr("localTag") : tr("remoteTag");
        const stLabel = !p.available ? tr("stateOffline") : (p.state === "playing" ? tr("statePlaying") : "");
        const label = [p.name, tag, stLabel].filter(Boolean).join(" · ");
        return `<option value="${esc(p.player_id)}"${active ? " selected" : ""}>${esc(label)}</option>`;
      }).join("");
    }

    const popBox = $("popoverPlayerList");
    if (!popBox) return;
    if (!state.players.length) {
      popBox.innerHTML = `<div class="muted" style="padding:10px;text-align:center;font-size:11.5px">${esc(tr("noDevices"))}</div>`;
      return;
    }
    popBox.innerHTML = state.players.map((p) => {
      const active = p.player_id === state.activeId;
      const dotCls = p.state === "playing" ? "playing" : (p.available ? "avail" : "");
      const tag = p.kind === "local" ? tr("localTag") : tr("remoteTag");
      const stLabel = !p.available ? tr("stateOffline") : (p.state === "playing" ? tr("statePlaying") : tr("stateIdle"));
      return `
        <button class="device-opt${active ? " active" : ""}${!p.available ? " offline" : ""}" data-pid="${esc(p.player_id)}" role="option" aria-selected="${active ? "true" : "false"}" type="button">
          <span class="dot ${dotCls}"></span>
          <span class="device-opt-main">
            <span class="device-opt-name">${esc(p.name)}</span>
            <span class="device-opt-meta">${esc(tag)} · ${esc(stLabel)}</span>
          </span>
          <span class="device-opt-check">${active ? "✓" : ""}</span>
        </button>`;
    }).join("");
  }

  function setDevicePopoverOpen(open) {
    state.devicePopoverOpen = Boolean(open);
    const pop = $("devicePopover");
    const btn = $("pbDevicePill");
    if (pop) pop.hidden = !state.devicePopoverOpen;
    if (btn) btn.setAttribute("aria-expanded", state.devicePopoverOpen ? "true" : "false");
  }

  function selectPlayerById(pid) {
    if (!pid) return;
    const found = state.players.find((p) => p.player_id === pid);
    state.activeId = pid;
    setDevicePopoverOpen(false);
    sendControl("select_player", pid).then((ok) => {
      if (ok && found) toast(tr("switchedDeviceToast", { name: found.name }));
    });
  }

  function renderPlayerBar() {
    const p = state.active;
    const trk = p && p.current_track;
    const playing = p && p.state === "playing";

    $("pbArt").innerHTML = artHtml(trk && trk.image_url, "♪");
    $("pbTitle").textContent = trk && trk.name ? trk.name : tr("idleTitle");
    const sub = trk ? [trk.artist, trk.album].filter(Boolean).join(" · ") : "";
    $("pbSub").textContent = sub || tr("idleSub");
    $("pbDeviceLabel").textContent = p ? p.name : "—";
    $("pbDevicePill").title = p ? `${tr("selectDevice")}: ${p.name}` : tr("selectDevice");

    $("pbPlayIcon").innerHTML = playing
      ? '<path d="M6 5h4v14H6zm8 0h4v14h-4z"/>'
      : '<path d="M8 5v14l11-7z"/>';

    const dur = Number((p && p.duration) || (trk && trk.duration) || 0);
    const el = Number(state.tickElapsed || 0);
    $("pbElapsed").textContent = fmt(el);
    $("pbDuration").textContent = fmt(dur);
    $("pbSeekFill").style.width = (dur > 0 ? Math.min(100, (el / dur) * 100) : 0).toFixed(1) + "%";

    const vol = p ? Number(p.volume ?? 75) : 75;
    if (document.activeElement !== $("pbVolSlider")) $("pbVolSlider").value = String(vol);
    $("pbMuteBtn").classList.toggle("active", Boolean(p && p.muted));
    $("pbVolWave").style.display = p && p.muted ? "none" : "";

    $("pbShuffleBtn").classList.toggle("active", Boolean(p && p.shuffle));
    const rep = (p && p.repeat) || "off";
    $("pbRepeatBtn").classList.toggle("active", rep !== "off");
    $("pbRepeatBtn").textContent = rep === "one" ? "↻1" : "↻";

    const qCount = p ? Number(p.queue_items_count || state.queue.length || 0) : 0;
    $("navQueueCount").hidden = qCount <= 0;
    $("navQueueCount").textContent = String(qCount);
  }

  function renderPlaylists() {
    $("playlistsMeta").textContent = tr("playlistsCount", { n: state.playlists.length });
    const side = $("sidePlaylistList");
    side.innerHTML = state.playlists.map((pl, idx) => `
      <button class="side-pl-item${state.openPlaylist && state.openPlaylist.uri === pl.uri ? " active" : ""}" data-open-pl="${idx}" type="button">
        ♫ ${esc(pl.name)}
      </button>`).join("");

    const grid = $("playlistGrid");
    if (!state.playlists.length) {
      grid.innerHTML = `<div class="empty-state">${esc(tr("emptyPlaylists"))}</div>`;
      return;
    }
    grid.innerHTML = state.playlists.map((pl, idx) => `
      <div class="pl-card" data-open-pl="${idx}">
        <div class="pl-cover">
          ${artHtml(pl.image_url, "♫")}
          <button class="pl-play-fab" data-play-pl="${idx}" type="button" title="${esc(tr("playAll"))}">▶</button>
        </div>
        <div class="pl-name">${esc(pl.name)}</div>
        <div class="pl-owner">${esc(pl.owner || pl.provider || "")}</div>
      </div>`).join("");
  }

  function renderTrackRows(container, items, { ctx = "track", currentIndex = -1 } = {}) {
    if (!items.length) {
      container.innerHTML = `<div class="empty-state">${esc(tr(ctx === "queue" ? "emptyQueue" : ctx === "recent" ? "emptyRecent" : "emptyTracks"))}</div>`;
      return;
    }
    container.innerHTML = items.map((it, i) => {
      const idx = it.index ?? i;
      const isCur = ctx === "queue" && currentIndex === idx;
      const actions = ctx === "queue"
        ? `<button class="row-pill" data-act="play" data-idx="${idx}" type="button">${esc(tr("playNow"))}</button>`
        : `
          <button class="row-pill" data-act="play" data-idx="${i}" type="button">${esc(tr("playNow"))}</button>
          <button class="row-pill" data-act="next" data-idx="${i}" type="button">${esc(tr("playNext"))}</button>
          <button class="row-pill" data-act="add" data-idx="${i}" type="button">${esc(tr("addQueue"))}</button>`;
      return `
        <div class="track-row${isCur ? " playing" : ""}" data-row-idx="${ctx === "queue" ? idx : i}">
          <span class="tr-num">${isCur ? "▶" : i + 1}</span>
          <div class="tr-art">${artHtml(it.image_url, it.media_type === "playlist" ? "♫" : "♪")}</div>
          <div class="tr-main">
            <div class="tr-name">${esc(it.name)}</div>
            <div class="tr-artist">${esc(it.artist || it.owner || it.media_type || "")}</div>
          </div>
          <div class="tr-album">${esc(it.album || "")}</div>
          <div class="tr-dur">${it.duration ? fmt(it.duration) : ""}</div>
          <div class="tr-actions">${actions}</div>
        </div>`;
    }).join("");
  }

  function renderPlaylistDetail() {
    const pl = state.openPlaylist;
    if (!pl) return;
    $("plHeroArt").innerHTML = artHtml(pl.image_url, "♫");
    $("plHeroTitle").textContent = pl.name;
    $("plHeroSub").textContent = [pl.owner || pl.provider, tr("tracksCount", { n: state.playlistTracks.length })].filter(Boolean).join(" · ");
    renderTrackRows($("plTrackTable"), state.playlistTracks, { ctx: "playlist" });
  }

  function bindRecentList(container, items) {
    container.onclick = (e) => {
      const btn = e.target.closest("[data-act]");
      const row = e.target.closest("[data-row-idx]");
      const idx = Number((btn || row)?.dataset.idx ?? row?.dataset.rowIdx ?? -1);
      const item = items[idx];
      if (!item) return;
      if (btn) { e.stopPropagation(); playItem(item, { option: btn.dataset.act }); return; }
      if (item.media_type === "playlist") openPlaylist(item);
      else playItem(item);
    };
  }

  function renderSearchDiscover(box) {
    const recent = state.recent.slice(0, 8);
    const playlists = state.playlists.map((pl, idx) => ({ pl, idx })).slice(0, 8);
    if (!recent.length && !playlists.length) {
      box.innerHTML = `<div class="search-discover"><div class="discover-hero">
        <div class="discover-hero-icon"><svg class="icon" viewBox="0 0 24 24"><path d="M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z"/><path d="M20 20l-4.2-4.2"/></svg></div>
        <div><div class="discover-title">${esc(tr("searchIntroTitle"))}</div><div class="muted">${esc(tr("emptySearch"))}</div></div>
      </div></div>`;
      return;
    }
    box.innerHTML = `<div class="search-discover">
      <div class="discover-hero">
        <div class="discover-hero-icon"><svg class="icon" viewBox="0 0 24 24"><path d="M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z"/><path d="M20 20l-4.2-4.2"/></svg></div>
        <div><div class="discover-title">${esc(tr("searchIntroTitle"))}</div><div class="muted">${esc(tr("searchIntroHint"))}</div></div>
      </div>
      ${recent.length ? `<div class="discover-section">
        <div class="discover-head"><div class="section-title">${esc(tr("recentShort"))}</div><button class="link-btn" type="button" data-discover-view="recent">${esc(tr("viewAll"))} →</button></div>
        <div class="track-table" id="searchRecentTable"></div>
      </div>` : ""}
      ${playlists.length ? `<div class="discover-section">
        <div class="discover-head"><div class="section-title">${esc(tr("playlistsLabel"))}</div><button class="link-btn" type="button" data-discover-view="playlists">${esc(tr("viewAll"))} →</button></div>
        <div class="pl-grid discover-pl-grid" id="searchPlaylistGrid">${playlists.map(({ pl, idx }) => `
          <div class="pl-card" data-open-pl="${idx}">
            <div class="pl-cover">${artHtml(pl.image_url, "♫")}<button class="pl-play-fab" data-play-pl="${idx}" type="button" title="${esc(tr("playAll"))}">▶</button></div>
            <div class="pl-name">${esc(pl.name)}</div>
            <div class="pl-owner">${esc(pl.owner || pl.provider || "")}</div>
          </div>`).join("")}</div>
      </div>` : ""}
    </div>`;

    const recBox = $("searchRecentTable");
    if (recBox) {
      renderTrackRows(recBox, recent, { ctx: "recent" });
      bindRecentList(recBox, recent);
    }
    const plGrid = $("searchPlaylistGrid");
    if (plGrid) {
      plGrid.onclick = (e) => {
        const playBtn = e.target.closest("[data-play-pl]");
        if (playBtn) {
          e.stopPropagation();
          const pl = state.playlists[Number(playBtn.dataset.playPl)];
          if (pl) playItem(pl);
          return;
        }
        const card = e.target.closest("[data-open-pl]");
        if (card) {
          const pl = state.playlists[Number(card.dataset.openPl)];
          if (pl) openPlaylist(pl);
        }
      };
    }
    box.querySelectorAll("[data-discover-view]").forEach((btn) => {
      btn.onclick = () => {
        const target = btn.dataset.discoverView;
        showView(target);
        if (target === "recent") loadRecent();
        if (target === "playlists") loadPlaylists();
      };
    });
  }

  function renderSearch() {
    const box = $("searchResultsBody");
    if (!state.searchResults) {
      renderSearchDiscover(box);
      return;
    }
    const r = state.searchResults;
    const sections = [
      { key: "tracks", title: tr("secTracks"), items: r.tracks || [] },
      { key: "playlists", title: tr("secPlaylists"), items: r.playlists || [] },
      { key: "albums", title: tr("secAlbums"), items: r.albums || [] },
      { key: "artists", title: tr("secArtists"), items: r.artists || [] },
    ].filter((s) => s.items.length > 0);

    if (!sections.length) {
      box.innerHTML = `<div class="empty-state">${esc(tr("noResults"))}</div>`;
      return;
    }

    box.innerHTML = "";
    sections.forEach((sec) => {
      const h = document.createElement("div");
      h.className = "section-title";
      h.textContent = `${sec.title} (${sec.items.length})`;
      box.appendChild(h);
      const tbl = document.createElement("div");
      tbl.className = "track-table";
      renderTrackRows(tbl, sec.items, { ctx: sec.key });
      tbl.onclick = (e) => {
        const btn = e.target.closest("[data-act]");
        const row = e.target.closest("[data-row-idx]");
        const idx = Number((btn || row)?.dataset.idx ?? row?.dataset.rowIdx ?? -1);
        const item = sec.items[idx];
        if (!item) return;
        if (btn) {
          e.stopPropagation();
          playItem(item, { option: btn.dataset.act });
          return;
        }
        if (item.media_type === "playlist") openPlaylist(item);
        else playItem(item);
      };
      box.appendChild(tbl);
    });
  }

  function renderQueue() {
    $("queuePlayerLabel").textContent = state.active ? state.active.name : "";
    renderTrackRows($("queueTable"), state.queue, {
      ctx: "queue",
      currentIndex: state.active ? state.active.current_index : -1,
    });
  }

  // ---- Data Loading ----
  async function syncState({ withQueue = false } = {}) {
    try {
      const data = await api("POST", "/api/music/state", {
        player_id: state.activeId,
        include_cover_data: false,
        include_queue: withQueue || state.view === "queue",
      });
      state.authenticated = Boolean(data.authenticated);
      if (data.server_url) state.serverUrl = data.server_url;
      if (data.server_name) state.serverName = data.server_name;
      if (data.server_version) state.serverVersion = data.server_version;
      state.currentUser = data.current_user || "";
      state.sendspinConnected = Boolean(data.sendspin_connected);
      state.localAvailable = Boolean(data.local_available);
      state.players = data.players || [];
      state.activeId = data.active_player_id || "";
      state.active = data.active_player || null;
      if (Array.isArray(data.queue) && (withQueue || state.view === "queue")) {
        state.queue = data.queue;
      }
      state.tickElapsed = Number((state.active && state.active.elapsed) || 0);

      renderConnection();
      renderPlayers();
      renderPlayerBar();
      if (state.view === "queue") renderQueue();

      if (!state.authenticated && state.view !== "setup") {
        $("cfgUrl").value = state.serverUrl;
        showView("setup");
      }
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function loadPlaylists() {
    try {
      const res = await api("GET", "/api/music/playlists?limit=100");
      state.playlists = res.playlists || [];
      renderPlaylists();
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function openPlaylist(pl) {
    state.openPlaylist = pl;
    state.playlistTracks = [];
    renderPlaylists();
    showView("playlistDetail");
    renderPlaylistDetail();
    try {
      const qs = new URLSearchParams({ item_id: pl.item_id, provider: pl.provider || "library", limit: "200" });
      const res = await api("GET", `/api/music/playlists/tracks?${qs}`);
      state.playlistTracks = res.tracks || [];
      renderPlaylistDetail();
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function loadRecent() {
    try {
      const res = await api("GET", "/api/music/recent?limit=24");
      state.recent = res.items || [];
      renderTrackRows($("recentTable"), state.recent, { ctx: "recent" });
      bindRecentList($("recentTable"), state.recent);
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function loadSearchDiscover() {
    try {
      const res = await api("GET", "/api/music/recent?limit=12");
      state.recent = res.items || [];
      if (!state.playlists.length) {
        const plRes = await api("GET", "/api/music/playlists?limit=100");
        state.playlists = plRes.playlists || [];
        renderPlaylists();
      }
      if (state.view === "search" && !state.searchQuery) renderSearch();
    } catch { /* search still works when suggestions cannot load */ }
  }

  async function loadQueue() {
    try {
      const qs = new URLSearchParams({ player_id: state.activeId, limit: "80" });
      const res = await api("GET", `/api/music/queue?${qs}`);
      state.queue = res.items || [];
      renderQueue();
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function runSearch() {
    const q = state.searchQuery.trim();
    if (!q) {
      state.searchResults = null;
      renderSearch();
      return;
    }
    showView("search");
    $("searchHeading").textContent = `${tr("navSearch")}: ${q}`;
    try {
      const qs = new URLSearchParams({ q, media_type: state.searchType, limit: "20" });
      state.searchResults = await api("GET", `/api/music/search?${qs}`);
      renderSearch();
    } catch (e) {
      toast(e.message, true);
    }
  }

  // ---- Playback Actions ----
  async function playItem(item, extra = {}) {
    try {
      const option = extra.option || "play";
      await api("POST", "/api/music/play", {
        uri: item.uri || "",
        media_type: item.media_type || "track",
        item_id: item.item_id || "",
        provider: item.provider || "library",
        stream_provider: item.stream_provider || "",
        stream_item_id: item.stream_item_id || "",
        name: item.name || "",
        artist: item.artist || "",
        album: item.album || "",
        duration: item.duration || 0,
        image_ref: item.image_ref || "",
        image_url: item.image_url || "",
        player_id: state.activeId,
        option,
        start_item: extra.start_item || "",
        start_index: extra.start_index || 0,
        shuffle: extra.shuffle ?? null,
      });
      toast(tr(option === "play" || option === "replace" ? "playingToast" : "queuedToast", { name: item.name || "Track" }));
      await syncState({ withQueue: true });
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function sendControl(action, value = "", index = 0) {
    try {
      await api("POST", "/api/music/control", {
        action,
        player_id: state.activeId,
        value: String(value),
        index,
      });
      await syncState({ withQueue: true });
      return true;
    } catch (e) {
      toast(e.message, true);
      return false;
    }
  }

  // ---- Event Wiring ----
  $("navMenu").onclick = (e) => {
    const btn = e.target.closest("[data-view]");
    if (!btn) return;
    if (!state.authenticated) { showView("setup"); return; }
    const v = btn.dataset.view;
    showView(v);
    if (v === "playlists") loadPlaylists();
    if (v === "recent") loadRecent();
    if (v === "queue") loadQueue();
    if (v === "search") {
      $("globalSearchInput").focus();
      renderSearch();
      void loadSearchDiscover();
    }
  };

  $("playerSelect").onchange = (e) => {
    selectPlayerById(e.target.value);
  };

  $("pbDevicePill").onclick = (e) => {
    e.stopPropagation();
    const next = !state.devicePopoverOpen;
    setDevicePopoverOpen(next);
    if (next) void syncState();
  };

  $("popoverPlayerList").onclick = (e) => {
    const btn = e.target.closest("[data-pid]");
    if (!btn) return;
    selectPlayerById(btn.dataset.pid);
  };

  $("popoverRefreshPlayersBtn").onclick = (e) => {
    e.stopPropagation();
    void syncState();
  };

  document.addEventListener("click", (e) => {
    if (!state.devicePopoverOpen) return;
    if (!e.target.closest("#devicePicker")) setDevicePopoverOpen(false);
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && state.devicePopoverOpen) setDevicePopoverOpen(false);
  });

  $("sidePlaylistList").onclick = (e) => {
    const btn = e.target.closest("[data-open-pl]");
    if (!btn) return;
    const pl = state.playlists[Number(btn.dataset.openPl)];
    if (pl) openPlaylist(pl);
  };

  $("playlistGrid").onclick = (e) => {
    const playBtn = e.target.closest("[data-play-pl]");
    if (playBtn) {
      e.stopPropagation();
      const pl = state.playlists[Number(playBtn.dataset.playPl)];
      if (pl) playItem(pl);
      return;
    }
    const card = e.target.closest("[data-open-pl]");
    if (card) {
      const pl = state.playlists[Number(card.dataset.openPl)];
      if (pl) openPlaylist(pl);
    }
  };

  $("backToPlaylistsBtn").onclick = () => showView("playlists");
  $("plPlayAllBtn").onclick = () => state.openPlaylist && playItem(state.openPlaylist);
  $("plShuffleBtn").onclick = () => state.openPlaylist && playItem(state.openPlaylist, { shuffle: true });

  $("plTrackTable").onclick = (e) => {
    const btn = e.target.closest("[data-act]");
    const row = e.target.closest("[data-row-idx]");
    const idx = Number((btn || row)?.dataset.idx ?? row?.dataset.rowIdx ?? -1);
    const trk = state.playlistTracks[idx];
    if (!trk) return;
    if (btn && btn.dataset.act !== "play") {
      e.stopPropagation();
      playItem(trk, { option: btn.dataset.act });
      return;
    }
    if (state.openPlaylist) {
      playItem(state.openPlaylist, { start_item: trk.uri, start_index: idx });
    } else {
      playItem(trk);
    }
  };

  bindRecentList($("recentTable"), state.recent);

  $("queueTable").onclick = (e) => {
    const btn = e.target.closest("[data-act]");
    const row = e.target.closest("[data-row-idx]");
    const idx = Number((btn || row)?.dataset.idx ?? row?.dataset.rowIdx ?? -1);
    if (idx >= 0) sendControl("play_index", idx, idx);
  };

  $("clearQueueBtn").onclick = () => sendControl("clear");

  function triggerGlobalSearch() {
    state.searchQuery = $("globalSearchInput").value.trim();
    $("clearSearchBtn").hidden = !state.searchQuery;
    runSearch();
  }
  $("globalSearchBtn").onclick = triggerGlobalSearch;
  $("globalSearchInput").addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.isComposing) {
      e.preventDefault();
      triggerGlobalSearch();
    }
  });
  $("globalSearchInput").oninput = (e) => {
    $("clearSearchBtn").hidden = !e.target.value;
  };
  $("clearSearchBtn").onclick = () => {
    $("globalSearchInput").value = "";
    $("clearSearchBtn").hidden = true;
    state.searchQuery = "";
    state.searchResults = null;
    renderSearch();
  };

  $("searchTypeChips").onclick = (e) => {
    const chip = e.target.closest("[data-type]");
    if (!chip) return;
    state.searchType = chip.dataset.type;
    $("searchTypeChips").querySelectorAll(".chip").forEach((c) => c.classList.toggle("active", c === chip));
    if (state.searchQuery) runSearch();
  };

  // Player Bar Controls
  $("pbPlayBtn").onclick = () => sendControl("play_pause");
  $("pbPrevBtn").onclick = () => sendControl("previous");
  $("pbNextBtn").onclick = () => sendControl("next");
  $("pbShuffleBtn").onclick = () => sendControl("shuffle", state.active && state.active.shuffle ? "false" : "true");
  $("pbRepeatBtn").onclick = () => sendControl("repeat", "");
  $("pbMuteBtn").onclick = () => sendControl("mute", state.active && state.active.muted ? "false" : "true");
  $("pbVolSlider").oninput = (e) => {
    clearTimeout(state.volTimer);
    const val = e.target.value;
    state.volTimer = setTimeout(() => sendControl("volume", val), 140);
  };
  $("pbSeekTrack").onclick = (e) => {
    const dur = Number((state.active && state.active.duration) || 0);
    if (!dur) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const sec = Math.floor(Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width)) * dur);
    state.tickElapsed = sec;
    renderPlayerBar();
    sendControl("seek", sec);
  };

  // Setup & Connection View
  function openSetup() {
    state.showReauthForm = false;
    $("cfgUrl").value = state.serverUrl;
    $("cfgPass").value = "";
    $("cfgToken").value = "";
    $("setupError").hidden = true;
    renderConnection();
    showView("setup");
  }
  $("settingsBtn").onclick = openSetup;
  $("connectBannerBtn").onclick = openSetup;
  $("setupCancelBtn").onclick = () => {
    state.showReauthForm = false;
    renderConnection();
  };
  $("connBackBtn").onclick = () => showView("playlists");
  $("connToggleFormBtn").onclick = () => {
    state.showReauthForm = !state.showReauthForm;
    $("setupError").hidden = true;
    renderConnection();
  };
  $("connTestBtn").onclick = async () => {
    $("connTestBtn").disabled = true;
    try {
      await syncState({ withQueue: false });
      toast(tr("testOkToast", { n: state.players.length }));
    } finally {
      $("connTestBtn").disabled = false;
    }
  };
  $("connLogoutBtn").onclick = async () => {
    $("connLogoutBtn").disabled = true;
    try {
      await api("POST", "/api/music/auth/logout");
      state.playlists = [];
      state.openPlaylist = null;
      state.playlistTracks = [];
      state.queue = [];
      state.showReauthForm = false;
      toast(tr("signedOutToast"));
      await syncState({ withQueue: false });
      showView("setup");
    } catch (err) {
      toast(err.message || "Logout failed", true);
    } finally {
      $("connLogoutBtn").disabled = false;
    }
  };
  $("refreshBtn").onclick = () => {
    syncState({ withQueue: true });
    if (state.authenticated) loadPlaylists();
  };
  $("refreshPlayersBtn").onclick = () => syncState();

  function setAuthTab(tab) {
    state.authTab = tab;
    $("tabAuthLogin").classList.toggle("active", tab === "login");
    $("tabAuthToken").classList.toggle("active", tab === "token");
    $("authLoginGroup").hidden = tab !== "login";
    $("authTokenGroup").hidden = tab !== "token";
  }
  $("tabAuthLogin").onclick = () => setAuthTab("login");
  $("tabAuthToken").onclick = () => setAuthTab("token");

  async function submitSetup() {
    $("setupError").hidden = true;
    $("setupSaveBtn").disabled = true;
    const server_url = $("cfgUrl").value.trim();
    try {
      if (state.authTab === "login") {
        await api("POST", "/api/music/auth/login", {
          server_url,
          username: $("cfgUser").value.trim(),
          password: $("cfgPass").value,
        });
      } else {
        await api("POST", "/api/music/config", {
          server_url,
          token: $("cfgToken").value.trim(),
        });
      }
      state.showReauthForm = false;
      $("cfgPass").value = "";
      $("cfgToken").value = "";
      toast(tr("connectedToast"));
      await syncState({ withQueue: true });
      showView("playlists");
      await loadPlaylists();
    } catch (err) {
      $("setupError").textContent = err.message || "Connection failed";
      $("setupError").hidden = false;
    } finally {
      $("setupSaveBtn").disabled = false;
    }
  }
  $("setupSaveBtn").onclick = () => void submitSetup();
  ["cfgUrl", "cfgUser", "cfgPass", "cfgToken"].forEach((id) => {
    $(id).addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) {
        e.preventDefault();
        void submitSetup();
      }
    });
  });

  // Theme & Language Sync with ihub host
  function setTheme(theme) {
    const val = theme === "light" ? "light" : "dark";
    document.documentElement.dataset.theme = val;
  }
  if (window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches) {
    setTheme("light");
  }
  window.addEventListener("message", (e) => {
    if (e.data && e.data.type === "ihub:theme") setTheme(e.data.theme);
  });

  // Live 1s timer + background poll
  setInterval(() => {
    if (!state.authenticated || !state.active || state.active.state !== "playing") return;
    const dur = Number(state.active.duration || 0);
    state.tickElapsed = Math.min(dur || 99999, state.tickElapsed + 1);
    $("pbElapsed").textContent = fmt(state.tickElapsed);
    if (dur > 0) $("pbSeekFill").style.width = Math.min(100, (state.tickElapsed / dur) * 100).toFixed(1) + "%";
  }, 1000);

  setInterval(() => {
    if (state.authenticated) syncState({ withQueue: state.view === "queue" });
  }, 5000);

  // Boot
  (async () => {
    try {
      const settings = await api("GET", "/api/settings");
      if (settings && settings.ui_language) {
        state.lang = settings.ui_language.startsWith("zh") ? "zh-CN" : "en";
      }
    } catch {}
    applyI18n();
    await syncState({ withQueue: true });
    if (state.authenticated) {
      showView("playlists");
      await loadPlaylists();
    }
  })();
})();
