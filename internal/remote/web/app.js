(function () {
  "use strict";
  var store = window.localStorage;
  var KEY = "yy_remote_v1";
  var THEME_KEY = "yy_remote_theme";
  var state = { token: "", deviceId: "", name: "", privJwk: null, pub: "" };
  try { Object.assign(state, JSON.parse(store.getItem(KEY) || "{}")); } catch (e) {}

  var $ = function (id) { return document.getElementById(id); };
  var views = ["pair", "chat"];
  var currentSession = "";
  var currentTitle = "";
  var mcpSession = null;
  var mcpReady = null;
  var mcpId = 0;
  // caps is the remote tools/list answer as a name->true set (null before
  // the check). A newer entry stays hidden unless hasCap() says the desktop
  // offers it, so an older desktop or a failed check degrades to hidden.
  var caps = null;
  var pollToken = 0;
  var streamAbort = null;
  var sessionAbort = null;
  var myTurns = {};
  // turnText is the running turn's whole reply text as last delivered by
  // text_delta: the runtime accumulates it across the turn's tool steps, so
  // the page keeps the cursor to show only the new part after a tool call.
  // streamText is what the reply bubble on screen holds.
  var turnText = "";
  var streamText = "";
  var turnRunning = false;
  var sending = false;
  // myTurn is the turn this device started and is following: the send
  // button becomes a stop button only for it (and only when the desktop
  // offers yy_cancel).
  var myTurn = "";
  var stopping = false;
  var sessions = [];
  var sessionsErr = "";
  // searchHits is the latest yy_search_sessions answer for the current
  // query; null when the query is empty or the capability is missing.
  var searchHits = null;
  var searchSeq = 0;
  var searchTimer = 0;
  // usage is the latest yy_usage answer for the remote workspace; null while
  // the tool is unavailable, the request is in flight or it failed (usageErr
  // then carries the message). usageSeq drops answers for an older request.
  var usage = null;
  var usageErr = "";
  var usageSeq = 0;
  // Workspace read-only view: wsGit/wsTree hold the latest yy_ws_git and root
  // yy_ws_tree answers; wsTreeKids caches expanded folders by path, wsTreeOpen
  // remembers which folders are expanded and wsTreeTrunc flags cut scans.
  var wsGit = null;
  var wsTree = null;
  var wsTreeKids = {};
  var wsTreeOpen = {};
  var wsTreeTrunc = {};
  var wsErr = "";
  var wsSeq = 0;
  var artifacts = [];
  var models = [];
  var modelCur = "";
  var modelErr = "";
  var autoOpen = true;
  var themePref = "system";
  try {
    var savedTheme = store.getItem(THEME_KEY);
    if (savedTheme === "light" || savedTheme === "dark" || savedTheme === "system") themePref = savedTheme;
  } catch (e) {}
  var themeBeforeSettings = null;
  var systemDark = false;
  try {
    systemDark = !!(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
  } catch (e) {}
  var settingsTab = "general";
  var toastTimer = 0;

  // ---- Small DOM helpers: everything is built with nodes and textContent,
  // so the page CSP (script-src 'self'; style-src 'self') stays unchanged.
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = text;
    return n;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function icon(name, cls) {
    var ns = "http://www.w3.org/2000/svg";
    var s = document.createElementNS(ns, "svg");
    s.setAttribute("class", "ic" + (cls ? " " + cls : ""));
    var u = document.createElementNS(ns, "use");
    u.setAttribute("href", "#i-" + name);
    s.appendChild(u);
    return s;
  }
  function iconWrap(name, cls, wrapCls) {
    var w = el("span", wrapCls);
    w.appendChild(icon(name, cls));
    return w;
  }

  function showToast(msg) {
    var t = $("toast");
    if (!t) return;
    t.textContent = msg;
    t.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { t.classList.add("hidden"); }, 2200);
  }

  // ---- Theme: the appearance preference lives on this device only.
  function applyTheme() {
    var t = resolveTheme(themePref, systemDark);
    document.documentElement.setAttribute("data-theme", t);
    var ico = $("theme-ico");
    if (ico) ico.setAttribute("href", t === "dark" ? "#i-sun" : "#i-moon");
    Array.prototype.forEach.call(document.querySelectorAll("#set-theme button"), function (b) {
      b.classList.toggle("on", b.dataset.setTheme === themePref);
    });
  }
  function setThemePref(pref, persist) {
    if (pref !== "system" && pref !== "light" && pref !== "dark") return;
    themePref = pref;
    if (persist) { try { store.setItem(THEME_KEY, pref); } catch (e) {} }
    applyTheme();
  }
  function themeLabel(pref) {
    if (pref === "light") return "浅色";
    if (pref === "dark") return "深色";
    return "跟随系统";
  }
  function cycleTheme() {
    var next = nextThemePref(themePref);
    setThemePref(next, true);
    showToast("外观：" + themeLabel(next));
  }

  function b64(buf) {
    var bytes = new Uint8Array(buf), s = "";
    for (var i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
    return btoa(s);
  }
  function randHex(n) {
    var b = new Uint8Array(n);
    crypto.getRandomValues(b);
    var s = "";
    for (var i = 0; i < b.length; i++) s += b[i].toString(16).padStart(2, "0");
    return s;
  }
  function sleep(ms) { return new Promise(function (r) { setTimeout(r, ms); }); }
  function save() { try { store.setItem(KEY, JSON.stringify(state)); } catch (e) {} }
  function shortID(id) { return id && id.length > 10 ? id.slice(0, 8) + "…" : (id || ""); }

  // ---- Connection state and top-level view switching.
  function setConn(kind, text) {
    var c = $("conn");
    if (!c) return;
    c.classList.remove("idle", "busy", "warn");
    c.classList.add(kind || "idle");
    $("conn-text").textContent = text;
  }
  function updateStatus() {
    if (!state.token) { setConn("idle", "未连接"); return; }
    var pending = $("pending");
    if (pending && pending.children.length) { setConn("warn", "等待你处理"); return; }
    if (turnRunning) { setConn("busy", "运行中"); return; }
    setConn("idle", "已连接");
  }
  function setHint(text) {
    var h = $("chat-msg");
    if (h) h.textContent = text || "";
  }
  function renderDevice() {
    var name = state.name || "这台设备";
    var id = state.deviceId || "";
    if ($("device-name")) $("device-name").textContent = name;
    if ($("device-meta")) $("device-meta").textContent = state.token ? ("已连接 · " + shortID(id)) : "未连接";
    if ($("set-device-line")) $("set-device-line").textContent = state.token ? (name + " · " + id) : "未配对";
  }
  function show(name) {
    views.forEach(function (v) {
      var n = $("view-" + v);
      if (n) n.classList.toggle("hidden", v !== name);
    });
    var paired = name === "chat";
    ["sidebar", "inspector", "ws-btn", "ws-sep", "screen-btn", "settings-btn"].forEach(function (id) {
      var n = $(id);
      if (n) n.classList.toggle("hidden", !paired);
    });
    if (!paired) {
      $("crumb-title").textContent = "连接电脑";
      closeWsPop();
      closeModelMenu();
      closeSide();
    } else {
      $("crumb-title").textContent = currentTitle || "会话";
    }
  }
  function closeSide() {
    $("app").classList.remove("side-open");
    syncScrim();
  }
  function openSide() {
    $("app").classList.add("side-open");
    syncScrim();
  }
  function syncScrim() {
    var open = !$("ws-pop").classList.contains("hidden") || $("app").classList.contains("side-open");
    $("scrim").classList.toggle("hidden", !open);
  }

  function authHeaders(extra) {
    var h = {
      "Authorization": "Bearer " + state.token,
      "X-YY-Device": state.deviceId,
      "X-YY-Time": String(Math.floor(Date.now() / 1000)),
      "X-YY-Nonce": randHex(16)
    };
    if (extra) Object.keys(extra).forEach(function (k) { h[k] = extra[k]; });
    return h;
  }

  async function mcpPost(body, notification) {
    var headers = authHeaders({
      "Content-Type": "application/json",
      "Accept": "application/json, text/event-stream"
    });
    if (mcpSession) headers["Mcp-Session-Id"] = mcpSession;
    var res = await fetch("/mcp", { method: "POST", headers: headers, body: JSON.stringify(body) });
    if (res.status === 401) { logout("已在桌面端移除或令牌失效，请重新配对。"); throw new Error("unauthorized"); }
    if (!res.ok) throw new Error("HTTP " + res.status);
    var sid = res.headers.get("Mcp-Session-Id");
    if (sid) mcpSession = sid;
    if (notification) return null;
    var ct = res.headers.get("Content-Type") || "";
    if (ct.indexOf("text/event-stream") >= 0) {
      var text = await res.text(), msgs = [];
      text.split("\n").forEach(function (line) {
        if (line.indexOf("data:") === 0) {
          try { msgs.push(JSON.parse(line.slice(5).trim())); } catch (e) {}
        }
      });
      for (var i = 0; i < msgs.length; i++) if (msgs[i] && msgs[i].id === body.id) return msgs[i];
      return msgs[msgs.length - 1] || null;
    }
    return await res.json();
  }

  async function ensureMcp() {
    if (mcpSession) return;
    if (!mcpReady) {
      mcpReady = (async function () {
        var init = await mcpPost({
          jsonrpc: "2.0", id: ++mcpId, method: "initialize",
          params: { protocolVersion: "2025-03-26", capabilities: {}, clientInfo: { name: "yy-pwa", version: "1.0" } }
        });
        if (!init || init.error) throw new Error("initialize failed");
        await mcpPost({ jsonrpc: "2.0", method: "notifications/initialized" }, true);
      })();
    }
    try { await mcpReady; } catch (e) { mcpReady = null; throw e; }
  }

  async function loadCaps() {
    try {
      await ensureMcp();
      var r = await mcpPost({ jsonrpc: "2.0", id: ++mcpId, method: "tools/list", params: {} });
      caps = toolSetFromList(r && r.result);
    } catch (e) {
      caps = {};
    }
    updateSendButton();
    if ($("session-search") && $("session-search").value.trim()) scheduleSearch();
    if (hasCap("yy_usage")) loadUsage();
    if ($("ws-pop") && !$("ws-pop").classList.contains("hidden")) loadWorkspace();
  }
  function hasCap(name) { return hasTool(caps, name); }

  async function tool(name, args) {
    await ensureMcp();
    var r = await mcpPost({ jsonrpc: "2.0", id: ++mcpId, method: "tools/call", params: { name: name, arguments: args || {} } });
    if (!r) throw new Error("no response");
    if (r.error) throw new Error(r.error.message || "error");
    var result = r.result || {};
    var text = (result.content && result.content[0] && result.content[0].text) || "";
    if (result.isError) throw new Error(text || "tool error");
    return text;
  }

  function stopSessionFollow() {
    pollToken++;
    if (sessionAbort) { try { sessionAbort.abort(); } catch (e) {} sessionAbort = null; }
  }
  function stopStream() {
    if (streamAbort) { try { streamAbort.abort(); } catch (e) {} streamAbort = null; }
  }

  function logout(msg) {
    // Keep the phone's key and name so pairing again is recognised as the
    // same device (the desktop updates its card instead of adding one).
    state = { token: "", deviceId: "", name: state.name || "", privJwk: state.privJwk || null, pub: state.pub || "" };
    try { store.removeItem(KEY); } catch (e) {}
    mcpSession = null; mcpReady = null; caps = null;
    stopSessionFollow(); stopStream();
    resetSearchHits();
    resetUsage();
    resetWs();
    currentSession = ""; currentTitle = "";
    sessions = []; models = []; modelCur = ""; modelErr = ""; artifacts = [];
    turnRunning = false; myTurn = "";
    updateSendButton();
    $("settings-modal").classList.add("hidden");
    $("pending").textContent = "";
    renderArtifacts(); renderDevice(); renderSessionList();
    $("pair-msg").textContent = msg || "";
    show("pair");
    updateStatus();
  }

  async function pair() {
    var code = $("pair-code").value.trim();
    var name = ($("pair-name").value.trim() || "我的手机").slice(0, 40);
    var msg = $("pair-msg");
    if (!/^\d{6}$/.test(code)) { msg.textContent = "配对码是 6 位数字。"; return; }
    if (!crypto.subtle || !crypto.subtle.generateKey) { msg.textContent = "这个浏览器不支持 Ed25519，请换用较新的浏览器。"; return; }
    try {
      var privKey, pub;
      if (state.privJwk && state.pub) {
        msg.textContent = "正在使用已保存的设备密钥…";
        privKey = await crypto.subtle.importKey("jwk", state.privJwk, { name: "Ed25519" }, true, ["sign"]);
        pub = state.pub;
      } else {
        msg.textContent = "正在生成设备密钥…";
        var kp = await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"]);
        pub = b64(await crypto.subtle.exportKey("raw", kp.publicKey));
        state.privJwk = await crypto.subtle.exportKey("jwk", kp.privateKey);
        state.pub = pub;
        privKey = kp.privateKey;
        save();
      }
      var platform = /iPhone|iPad|iPod/.test(navigator.userAgent) ? "ios" : (/Android/.test(navigator.userAgent) ? "android" : "web");
      var payload = "yy-pair-v1\n" + code + "\n" + name + "\n" + platform + "\n" + pub;
      var sig = b64(await crypto.subtle.sign("Ed25519", privKey, new TextEncoder().encode(payload)));
      msg.textContent = "正在配对…";
      var res = await fetch("/pair", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ code: code, name: name, platform: platform, pubkey: pub, sig: sig })
      });
      var data = await res.json();
      if (!res.ok) { msg.textContent = data.error || ("配对失败（HTTP " + res.status + "）"); return; }
      state.token = data.token; state.deviceId = data.device_id; state.name = name;
      save(); msg.textContent = ""; $("pair-code").value = "";
      autoOpen = false;
      renderDevice();
      newChat();
      loadSessions();
      loadCaps();
      updateStatus();
    } catch (e) { msg.textContent = "配对失败：" + e.message; }
  }

  // ---- Sidebar: sessions, search highlight, day groups and status badges.
  function stateOf(s) {
    if (s.id === currentSession) {
      if ($("pending").children.length) return "waiting";
      if (turnRunning) return "running";
    }
    return s.state || "";
  }
  function titleNode(title, query) {
    var span = el("span", "stitle");
    highlightParts(title || "", query).forEach(function (p) {
      if (p.hit) span.appendChild(el("span", "hl", p.text));
      else span.appendChild(document.createTextNode(p.text));
    });
    return span;
  }
  function previewNode(text, query) {
    var div = el("div", "sprev");
    highlightParts(text, query).forEach(function (p) {
      if (p.hit) div.appendChild(el("span", "hl", p.text));
      else div.appendChild(document.createTextNode(p.text));
    });
    return div;
  }
  function resetSearchHits() {
    searchSeq++;
    clearTimeout(searchTimer);
    searchHits = null;
  }
  // scheduleSearch keeps the title filter instant and asks the desktop for
  // content matches after a short pause; the sequence number drops answers
  // for an older query.
  function scheduleSearch() {
    var q = $("session-search") ? $("session-search").value.trim() : "";
    resetSearchHits();
    renderSessionList();
    if (!q || !hasCap("yy_search_sessions")) return;
    var seq = searchSeq;
    searchTimer = setTimeout(function () { runSearch(q, seq); }, 180);
  }
  async function runSearch(q, seq) {
    var got = null;
    try {
      var text = await tool("yy_search_sessions", { query: q });
      if (seq === searchSeq) got = parseSearchResult(text);
    } catch (e) {
      got = null;
    }
    if (seq !== searchSeq) return;
    searchHits = got;
    renderSessionList();
  }
  function sessionRow(s, query) {
    var row = el("button", "sess" + (s.id === currentSession ? " active" : ""));
    row.type = "button";
    var top = el("div", "srow");
    top.appendChild(titleNode(s.title, query));
    if (s.state === "running" || s.state === "waiting") {
      var tag = el("span", "stag " + (s.state === "waiting" ? "wait" : "run"));
      tag.appendChild(el("span", "d"));
      tag.appendChild(document.createTextNode(s.state === "waiting" ? "待处理" : "运行中"));
      top.appendChild(tag);
    } else if (s.failed > 0) {
      top.appendChild(el("span", "stag fail", s.failed + " 失败"));
    }
    row.appendChild(top);
    if (s.preview) row.appendChild(previewNode(s.preview, query));
    var meta = [s.updated, s.turns].filter(function (x) { return !!x; }).join(" · ");
    if (meta) row.appendChild(el("div", "smeta tnum", meta));
    row.addEventListener("click", function () { openSession(s.id, s.title); });
    return row;
  }
  function contentHitRow(h, query) {
    var row = el("button", "sess" + (h.sid === currentSession ? " active" : ""));
    row.type = "button";
    var prev = el("div", "sprev");
    var parts = h.spans.length ? searchSpansParts(h.snippet, h.spans) : highlightParts(h.snippet, query);
    parts.forEach(function (p) {
      if (p.hit) prev.appendChild(el("span", "hl", p.text));
      else prev.appendChild(document.createTextNode(p.text));
    });
    row.appendChild(prev);
    var src = sessions.filter(function (s) { return s.id === h.sid; })[0];
    var meta = [h.title, src && src.updated].filter(function (x) { return !!x; }).join(" · ");
    if (meta) row.appendChild(el("div", "smeta tnum", meta));
    row.addEventListener("click", function () { openSession(h.sid, h.title); });
    return row;
  }
  function renderSessionList() {
    var box = $("session-list");
    if (!box) return;
    clear(box);
    if (!state.token) return;
    if (!sessions.length) {
      box.appendChild(el("div", "side-empty", sessionsErr ? ("读取会话失败：" + sessionsErr) : "远程工作区里还没有会话。"));
      return;
    }
    var q = $("session-search") ? $("session-search").value : "";
    var qn = normalizeQuery(q);
    var list = sessions.map(function (s) {
      return { id: s.id, title: s.title, updated: s.updated, turns: s.turns, preview: s.preview || "", failed: s.failed || 0, state: stateOf(s) };
    });
    var shown = filterSessions(list, q, "all");
    var hitData = qn && hasCap("yy_search_sessions") && searchHits ? contentHitItems(searchHits) : { total: 0, items: [] };
    if (!shown.length && !hitData.items.length) {
      box.appendChild(el("div", "side-empty", "没有匹配的会话"));
      return;
    }
    if (!qn) {
      groupSessionsByDay(shown, new Date()).forEach(function (g) {
        box.appendChild(el("div", "group-label", g.label));
        g.items.forEach(function (s) { box.appendChild(sessionRow(s, q)); });
      });
      return;
    }
    if (shown.length) {
      var titleHead = el("div", "group-label");
      titleHead.appendChild(el("span", "", "匹配 " + shown.length + " 个会话"));
      titleHead.appendChild(el("span", "", "标题"));
      box.appendChild(titleHead);
      shown.forEach(function (s) { box.appendChild(sessionRow(s, q)); });
    }
    if (hitData.items.length) {
      var hitHead = el("div", "group-label");
      hitHead.appendChild(el("span", "", "消息内容命中 " + hitData.total + " 处"));
      hitHead.appendChild(el("span", "", "全文检索"));
      box.appendChild(hitHead);
      hitData.items.forEach(function (h) { box.appendChild(contentHitRow(h, q)); });
    }
  }
  async function loadSessions() {
    if (!state.token) return;
    try {
      var text = await tool("yy_list_sessions", {});
      sessions = parseSessionsText(text);
      sessionsErr = "";
    } catch (e) {
      sessionsErr = e.message;
    }
    renderSessionList();
    if (autoOpen) {
      autoOpen = false;
      if (!currentSession && sessions.length) openSession(sessions[0].id, sessions[0].title);
    }
  }

  // ---- Thread rendering.
  function threadInner() {
    var inner = $("messages").querySelector(".thread-inner");
    if (!inner) {
      clear($("messages"));
      inner = el("div", "thread-inner");
      $("messages").appendChild(inner);
    }
    return inner;
  }
  function clearThread() {
    clear($("messages"));
    var inner = el("div", "thread-inner");
    $("messages").appendChild(inner);
  }
  function emptyThread() {
    var inner = threadInner();
    if (inner.children.length) return;
    inner.appendChild(el("div", "thread-empty", "开始新对话：在下方输入你想让 yy 做的事。远程会话在桌面端选定的远程工作区运行；审批与提问会出现在这里。"));
  }
  function removeEmpty() {
    var e = $("messages").querySelector(".thread-empty");
    if (e && e.parentNode) e.parentNode.removeChild(e);
  }
  function scrollThread() {
    var m = $("messages");
    m.scrollTop = m.scrollHeight;
  }
  function appendThread(node) {
    var inner = threadInner();
    removeEmpty();
    inner.appendChild(node);
    scrollThread();
    return node;
  }
  function lastThreadEl() {
    var inner = $("messages").querySelector(".thread-inner");
    return inner ? inner.lastElementChild : null;
  }
  function setMarkdown(node, text) {
    clear(node);
    renderMarkdown(document, node, text || "");
  }
  function userBubble(text) {
    var wrap = el("div", "umsg");
    wrap.appendChild(el("div", "ububble", text));
    return appendThread(wrap);
  }
  function assistantBubble(text) {
    var wrap = el("div", "asst");
    var md = el("div", "md");
    if (text) setMarkdown(md, text);
    wrap.appendChild(md);
    return appendThread(wrap);
  }
  function toolStep(ev) {
    var step = el("div", "step");
    step.appendChild(el("span", "verb", (ev.lead || ev.tool || "tool").toString()));
    step.appendChild(el("span", "target", ev.strong || ""));
    step.appendChild(el("span", "rmeta", ev.tail || ""));
    return appendThread(step);
  }
  function lastStep() {
    var inner = $("messages").querySelector(".thread-inner");
    if (!inner) return null;
    for (var n = inner.lastElementChild; n; n = n.previousElementSibling) {
      if (n.classList && n.classList.contains("step")) return n;
    }
    return null;
  }
  function lastStreamingAsst() {
    var last = lastThreadEl();
    if (last && last.classList.contains("asst") && last.classList.contains("streaming")) return last;
    return null;
  }
  function stopStreaming() {
    var last = lastThreadEl();
    if (last && last.classList.contains("streaming")) last.classList.remove("streaming");
  }
  function removeCard(id) {
    var node = document.getElementById(id);
    if (node) node.remove();
  }
  function isMine(ev) { return !!(ev.turn && myTurns[ev.turn]); }

  // ---- Inspector artifacts.
  function fmtSize(n) {
    if (!n) return "";
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    return (n / 1048576).toFixed(1) + " MB";
  }
  function artifactCard(a) {
    var card = el("div", "acard");
    var name = a.name || a.path || "文件";
    var dot = name.lastIndexOf(".");
    var ext = dot >= 0 ? name.slice(dot + 1).toUpperCase() : "FILE";
    card.appendChild(el("span", "aico" + (ext === "MD" ? " md" : ""), ext.slice(0, 3)));
    var text = el("div", "atext");
    text.appendChild(el("div", "aname", name));
    if (a.path) text.appendChild(el("div", "apath", a.path));
    card.appendChild(text);
    var meta = [a.action, fmtSize(a.size)].filter(function (x) { return !!x; }).join(" · ");
    if (meta) card.appendChild(el("div", "ameta tnum", meta));
    return card;
  }
  function renderArtifacts() {
    var list = $("artifact-list");
    if (!list) return;
    clear(list);
    if ($("art-n")) $("art-n").textContent = String(artifacts.length);
    if ($("artifact-empty")) $("artifact-empty").classList.toggle("hidden", artifacts.length > 0);
    artifacts.forEach(function (a) { list.appendChild(artifactCard(a)); });
  }
  function addArtifact(ev) {
    artifacts.push({ name: ev.name || "", path: ev.path || "", action: ev.action || "", size: ev.size || 0, preview: ev.preview || "" });
    if (artifacts.length > 40) artifacts = artifacts.slice(artifacts.length - 40);
    renderArtifacts();
  }

  // ---- Session open / new chat / follow.
  function resetThreadChrome() {
    $("chat-title").textContent = currentTitle || "新对话";
    $("crumb-title").textContent = currentTitle || "新对话";
    $("chat-meta").textContent = "";
    if ($("ws-session")) $("ws-session").textContent = currentSession ? (currentTitle || "—") : "新对话（未发送）";
    $("pending").textContent = "";
    $("screen-box").classList.add("hidden");
    artifacts = [];
    renderArtifacts();
  }
  function newChat() {
    stopSessionFollow(); stopStream();
    currentSession = ""; currentTitle = "新对话";
    turnRunning = false; myTurn = ""; turnText = ""; streamText = "";
    autoOpen = false;
    resetThreadChrome();
    clearThread(); emptyThread();
    setHint("");
    show("chat");
    renderSessionList();
    updateStatus();
    updateSendButton();
    closeSide();
    if ($("prompt")) $("prompt").focus();
    if (state.token) loadModels("");
  }
  async function openSession(id, title) {
    stopSessionFollow(); stopStream();
    currentSession = id; currentTitle = title || "会话";
    turnRunning = false; myTurn = ""; turnText = ""; streamText = "";
    autoOpen = false;
    resetThreadChrome();
    clearThread();
    setHint("");
    show("chat");
    renderSessionList();
    closeSide();
    try {
      var text = await tool("yy_read_session", { id: id, limit: 30 });
      parseSessionText(text).forEach(function (m) {
        if (m.role === "user") {
          var body = cleanUserText(m.text);
          if (body) userBubble(body);
        } else if (m.role === "assistant") {
          var reply = cleanAssistantText(m.text);
          if (reply) assistantBubble(reply);
        }
      });
      if (!threadInner().children.length) emptyThread();
    } catch (e) { setHint(e.message); }
    followSession(id, pollToken);
    if (state.token) loadModels(id);
    updateStatus();
    updateSendButton();
  }

  // followSession follows the open chat: turns started by this device are
  // drawn by followTurn (myTurns), turns started by another device are shown
  // read-only as they stream. It reconnects with the last sequence number and
  // falls back to yy_turn polling when the stream keeps failing.
  async function followSession(sid, token) {
    var since = 0, failures = 0;
    while (token === pollToken) {
      var ctrl = new AbortController();
      sessionAbort = ctrl;
      try {
        var res = await fetch("/events?session=" + encodeURIComponent(sid) + "&since=" + since, {
          headers: authHeaders({ "Accept": "text/event-stream" }), signal: ctrl.signal, cache: "no-store"
        });
        if (res.status === 401) { logout("已在桌面端移除或令牌失效，请重新配对。"); return; }
        if (!res.ok || !res.body || !res.body.getReader) throw new Error("stream unavailable");
        failures = 0;
        var reader = res.body.getReader(), dec = new TextDecoder(), buf = "";
        for (;;) {
          var chunk = await reader.read();
          if (chunk.done) break;
          buf += dec.decode(chunk.value, { stream: true });
          var idx;
          while ((idx = buf.indexOf("\n\n")) >= 0) {
            var frame = buf.slice(0, idx); buf = buf.slice(idx + 2);
            var data = "";
            frame.split("\n").forEach(function (line) {
              if (line.indexOf("data:") === 0) data += line.slice(5).trim();
            });
            if (!data) continue;
            var ev;
            try { ev = JSON.parse(data); } catch (e) { continue; }
            if (ev.seq) since = ev.seq;
            if (ev.turn && myTurns[ev.turn]) continue;
            handleEvent(ev);
          }
        }
      } catch (e) {
        if (token !== pollToken) return;
        failures++;
        if (failures >= 3) {
          // Poll the chat's latest turn until the stream can be reopened.
          for (;;) {
            if (token !== pollToken) return;
            try {
              var page = JSON.parse(await tool("yy_turn", { session_id: sid, since: since }));
              (page.events || []).forEach(function (ev) {
                if (ev.seq) since = ev.seq;
                if (ev.turn && myTurns[ev.turn]) return;
                handleEvent(ev);
              });
              if (page.reset) since = page.next || since;
            } catch (err) { /* keep trying while the chat stays open */ }
            await sleep(1000);
            if (failures > 0) { failures = 0; break; }
          }
          continue;
        }
      }
      await sleep(1200);
    }
  }

  function handleEvent(ev) {
    if (ev.type === "user_message") {
      turnText = ""; streamText = "";
      var ut = cleanUserText(ev.text || "");
      var lastMine = lastThreadEl();
      if (ut && !(lastMine && lastMine.classList.contains("umsg") && lastMine.textContent === ut)) {
        userBubble(ut);
      }
      turnRunning = true;
      setHint("yy 正在处理…");
      updateStatus(); renderSessionList(); updateSendButton();
    } else if (ev.type === "text_delta") {
      var full = ev.text || "";
      var delta = full;
      if (turnText && full.indexOf(turnText) === 0) delta = full.slice(turnText.length);
      else if (turnText && turnText.indexOf(full) === 0) return;
      turnText = full;
      if (!delta) return;
      var bubble = lastStreamingAsst();
      if (!bubble) {
        bubble = assistantBubble("");
        bubble.classList.add("streaming");
        streamText = "";
      }
      streamText += delta;
      setMarkdown(bubble.firstChild, streamText);
      scrollThread();
    } else if (ev.type === "text_reset") {
      turnText = ""; streamText = "";
      var l2 = lastStreamingAsst();
      if (l2) setMarkdown(l2.firstChild, "");
    } else if (ev.type === "tool_call") {
      toolStep(ev);
      stopStreaming();
      streamText = "";
    } else if (ev.type === "tool_result") {
      if (ev.error || ev.text) {
        var step = lastStep();
        if (step) {
          if (ev.error) step.classList.add("fail");
          var rm = step.querySelector(".rmeta");
          if (rm) rm.textContent = ev.error || ev.text;
        }
      }
    } else if (ev.type === "status") {
      if (ev.text) setHint(ev.text);
      else if (ev.phase === "queued") setHint("排队中，等当前任务结束就会开始…");
      else if (ev.phase === "thinking") setHint("yy 正在思考…");
      else if (ev.phase === "running" || ev.phase === "tool") { turnRunning = true; updateStatus(); renderSessionList(); updateSendButton(); }
    } else if (ev.type === "artifact") {
      addArtifact(ev);
    } else if (ev.type === "approval_request") {
      appendApproval(ev);
    } else if (ev.type === "approval_answer") {
      removeCard("card-" + ev.approval_id);
      updateStatus(); renderSessionList();
    } else if (ev.type === "ask_user_request") {
      appendQuestion(ev);
    } else if (ev.type === "ask_user_answer") {
      removeCard("card-" + ev.ask_id);
      updateStatus(); renderSessionList();
    } else if (ev.type === "turn_done") {
      turnFinished(ev);
    } else if (ev.type === "reset") {
      if (currentSession) openSession(currentSession, currentTitle);
    } else if (ev.type === "error") {
      var errStep = el("div", "step fail");
      errStep.appendChild(el("span", "verb", "ERROR"));
      errStep.appendChild(el("span", "target", ev.error || ""));
      appendThread(errStep);
      turnRunning = false;
      updateStatus(); renderSessionList(); updateSendButton();
    }
  }

  function appendApproval(ev) {
    var card = el("div", "card approval");
    card.id = "card-" + ev.approval_id;
    card.appendChild(el("div", "name", "yy 请求批准 · " + (ev.tool || "")));
    if (ev.summary) card.appendChild(el("div", "summary", ev.summary));
    if (ev.impact) card.appendChild(el("div", "impact", ev.impact));
    var note = el("div", "note", "远程审批没有「记住允许」" + (ev.expires_in ? " · " + ev.expires_in + " 秒后自动拒绝" : ""));
    if (isMine(ev)) {
      var actions = el("div", "actions");
      var deny = el("button", "deny", "拒绝");
      deny.type = "button";
      var allow = el("button", "allow", "允许一次");
      allow.type = "button";
      deny.addEventListener("click", function () { answerApproval(ev.approval_id, false, card); });
      allow.addEventListener("click", function () { answerApproval(ev.approval_id, true, card); });
      actions.appendChild(deny);
      actions.appendChild(allow);
      card.appendChild(note);
      card.appendChild(actions);
    } else {
      card.appendChild(el("div", "note", "等待发起这条任务的设备审批（只读跟随）"));
    }
    $("pending").appendChild(card);
    updateStatus(); renderSessionList();
  }

  function appendQuestion(ev) {
    var card = el("div", "card");
    card.id = "card-" + ev.ask_id;
    card.appendChild(el("div", "name", "yy 提问"));
    card.appendChild(el("div", "summary", ev.question || ""));
    var picked = [];
    var mineQ = isMine(ev);
    var submitQ = function (text) {
      var parts = picked.slice();
      if (text) parts.push(text);
      if (!parts.length || !mineQ) return;
      answerQuestion(ev.ask_id, parts.join("、"), card);
    };
    if (ev.options && ev.options.length) {
      var opts = el("div", "options");
      ev.options.forEach(function (o) {
        var b = el("button", "", o);
        b.type = "button";
        if (ev.multi) {
          b.addEventListener("click", function () {
            var i = picked.indexOf(o);
            if (i >= 0) { picked.splice(i, 1); b.classList.remove("picked"); }
            else { picked.push(o); b.classList.add("picked"); }
          });
        } else {
          b.addEventListener("click", function () { submitQ(o); });
        }
        opts.appendChild(b);
      });
      card.appendChild(opts);
    }
    if (!mineQ) {
      card.appendChild(el("div", "note", "等待发起这条任务的设备回答（只读跟随）"));
      $("pending").appendChild(card);
      updateStatus(); renderSessionList();
      return;
    }
    if (ev.multi) card.appendChild(el("div", "note", "可多选，然后点「回答」。"));
    var form = el("form", "ask-form");
    var inp = el("input", "");
    inp.placeholder = "自定义回答…";
    var send = el("button", "", "回答");
    send.type = "submit";
    form.appendChild(inp);
    form.appendChild(send);
    form.addEventListener("submit", function (e) { e.preventDefault(); submitQ(inp.value.trim()); });
    card.appendChild(form);
    $("pending").appendChild(card);
    updateStatus(); renderSessionList();
  }

  async function answerApproval(id, allow, card) {
    Array.prototype.forEach.call(card.querySelectorAll("button"), function (b) { b.disabled = true; });
    try {
      await tool("yy_approve", { approval_id: id, allow: allow });
      card.remove();
      updateStatus(); renderSessionList();
    } catch (e) {
      setHint(e.message);
      Array.prototype.forEach.call(card.querySelectorAll("button"), function (b) { b.disabled = false; });
    }
  }
  async function answerQuestion(id, answer, card) {
    try {
      await tool("yy_answer", { ask_id: id, answer: answer });
      card.remove();
      updateStatus(); renderSessionList();
    } catch (e) { setHint(e.message); }
  }

  function turnFinished(ev) {
    // A turn_done seen on the chat stream for another device's turn must
    // not clear this device's running turn or its stop button.
    if (ev && ev.turn && myTurn && ev.turn !== myTurn) return;
    stopStreaming();
    turnText = ""; streamText = "";
    turnRunning = false;
    myTurn = "";
    setHint(ev && ev.canceled ? "已停止本轮" : "");
    updateStatus(); renderSessionList(); updateSendButton();
    if (state.token) loadSessions();
  }

  async function pollTurn(turnId, since, token) {
    for (;;) {
      if (token !== pollToken) return;
      var page;
      try { page = JSON.parse(await tool("yy_turn", { turn_id: turnId, since: since })); }
      catch (e) { setHint(e.message); turnRunning = false; myTurn = ""; updateSendButton(); updateStatus(); return; }
      if (page.reset && currentSession) await openSession(currentSession, currentTitle);
      var sawDone = false;
      (page.events || []).forEach(function (ev) {
        if (ev.type === "turn_done") sawDone = true;
        handleEvent(ev);
      });
      since = page.next || since;
      if (page.done) { if (!sawDone) turnFinished(); return; }
      await sleep(700);
    }
  }

  // followTurn reads a turn's events from the SSE stream with fetch() (an
  // EventSource cannot send the Authorization headers). Each reconnect
  // passes the last sequence number so nothing is missed; when streaming is
  // unavailable or keeps failing it falls back to yy_turn polling.
  async function followTurn(turnId, since, token) {
    var failures = 0;
    while (token === pollToken) {
      var ctrl = new AbortController();
      streamAbort = ctrl;
      try {
        var res = await fetch("/events?turn=" + encodeURIComponent(turnId) + "&since=" + since, {
          headers: authHeaders({ "Accept": "text/event-stream" }), signal: ctrl.signal, cache: "no-store"
        });
        if (res.status === 401) { logout("已在桌面端移除或令牌失效，请重新配对。"); return; }
        if (!res.ok || !res.body || !res.body.getReader) throw new Error("stream unavailable");
        failures = 0;
        var reader = res.body.getReader(), dec = new TextDecoder(), buf = "", done = false, finished = false;
        while (!done) {
          var chunk = await reader.read();
          if (chunk.done) break;
          buf += dec.decode(chunk.value, { stream: true });
          var idx;
          while ((idx = buf.indexOf("\n\n")) >= 0) {
            var frame = buf.slice(0, idx); buf = buf.slice(idx + 2);
            var data = "";
            frame.split("\n").forEach(function (line) {
              if (line.indexOf("data:") === 0) data += line.slice(5).trim();
            });
            if (!data) continue;
            var ev;
            try { ev = JSON.parse(data); } catch (e) { continue; }
            if (ev.seq) since = ev.seq;
            handleEvent(ev);
            if (ev.type === "turn_done") { finished = true; done = true; break; }
          }
        }
        if (done || token !== pollToken) { if (!finished) turnFinished(); return; }
      } catch (e) {
        if (token !== pollToken) return;
        failures++;
        if (failures >= 3) {
          setHint("实时连接中断，改为轮询…");
          return pollTurn(turnId, since, token);
        }
      }
      await sleep(1200);
    }
  }

  // ---- Stop the running turn from the send button.
  // canStop is true only while this device's own turn is running and the
  // desktop offers yy_cancel (capability negotiation hides it otherwise).
  function canStop() { return !!myTurn && turnRunning && hasCap("yy_cancel"); }
  function updateSendButton() {
    var btn = $("send-btn"), ico = $("send-ico");
    if (!btn) return;
    var stop = canStop();
    btn.classList.toggle("stop", stop);
    btn.type = stop ? "button" : "submit";
    var label = stop ? "停止" : "发送";
    btn.title = label;
    btn.setAttribute("aria-label", label);
    if (ico) ico.setAttribute("href", stop ? "#i-stop" : "#i-send");
  }
  async function stopTurn() {
    if (!canStop() || stopping) return;
    stopping = true;
    var turn = myTurn;
    setHint("正在停止…");
    try {
      var r = JSON.parse(await tool("yy_cancel", { turn_id: turn }));
      if (r && r.canceled) setHint("已停止本轮");
    } catch (e) {
      setHint(e.message);
    } finally {
      stopping = false;
    }
  }

  async function sendPrompt(e) {
    if (e) e.preventDefault();
    if (sending) return;
    var input = $("prompt"), text = input.value.trim();
    if (!text) return;
    if (!state.token) return;
    input.value = "";
    threadInner();
    removeEmpty();
    userBubble(text);
    setHint("yy 正在处理…");
    turnRunning = true;
    updateStatus(); renderSessionList();
    var cid = "c" + Date.now() + "-" + randHex(4);
    var args = { prompt: text, client_msg_id: cid };
    if (currentSession) args.session_id = currentSession;
    sending = true;
    $("send-btn").disabled = true;
    try {
      var r = JSON.parse(await tool("yy_ask", args));
      myTurns[r.turn_id] = true;
      myTurn = r.turn_id;
      updateSendButton();
      pollToken++;
      if (!currentSession && r.session_id) {
        currentSession = r.session_id;
        followSession(r.session_id, pollToken);
        loadSessions();
      }
      if (r.queued) setHint("这条消息排队中，等当前任务结束就会开始…");
      followTurn(r.turn_id, 0, pollToken);
    } catch (err) {
      setHint(err.message);
      turnRunning = false;
      myTurn = "";
      updateSendButton();
      updateStatus(); renderSessionList();
    } finally {
      sending = false;
      $("send-btn").disabled = false;
    }
  }

  // ---- Model pill in the composer dock and the model settings page.
  function modelLabelOf(m) { return m.name || m.id || ""; }
  function isCurrentModel(m) { return m.id === modelCur || (!modelCur && !!m.active); }
  function renderModelPill() {
    var label = "模型";
    models.forEach(function (m) { if (isCurrentModel(m)) label = modelLabelOf(m) || label; });
    if ($("model-name")) $("model-name").textContent = label;
  }
  function renderModelMenu() {
    var menu = $("model-menu");
    if (!menu) return;
    clear(menu);
    menu.appendChild(el("div", "mm-head", "选择模型 · 仅影响当前会话 · 从下一回合生效"));
    if (modelErr) {
      menu.appendChild(el("div", "mm-empty", "读取模型失败：" + modelErr));
    } else if (!models.length) {
      menu.appendChild(el("div", "mm-empty", "桌面端还没有配置模型。"));
    } else {
      models.forEach(function (m) {
        var item = el("div", "mm-item" + (isCurrentModel(m) ? " on" : ""));
        item.setAttribute("role", "menuitem");
        item.appendChild(iconWrap("spark", "xs", "mm-ico"));
        item.appendChild(el("span", "", modelLabelOf(m)));
        item.appendChild(iconWrap("check", "sm", "mm-check"));
        item.addEventListener("click", function () { pickModel(m.id); });
        menu.appendChild(item);
      });
    }
    menu.appendChild(el("div", "mm-sep"));
    menu.appendChild(el("div", "mm-note", "切换在下一回合生效；端点与密钥只在桌面端，远程端不读取。"));
  }
  function renderSettingsModels() {
    var box = $("set-model-list");
    if (!box) return;
    clear(box);
    if (modelErr) {
      box.appendChild(el("div", "mm-empty", "读取模型失败：" + modelErr));
      return;
    }
    if (!models.length) {
      box.appendChild(el("div", "mm-empty", "还没有读取到模型清单。桌面端「设置 › 模型」添加后会显示在这里。"));
      return;
    }
    models.forEach(function (m) {
      var row = el("div", "mrow");
      row.appendChild(iconWrap("spark", "sm", "mico"));
      var txt = el("div", "mtext");
      txt.appendChild(el("div", "mname", modelLabelOf(m)));
      txt.appendChild(el("div", "msub", m.model || m.id || ""));
      row.appendChild(txt);
      if (isCurrentModel(m)) row.appendChild(el("span", "mcur", "当前会话"));
      box.appendChild(row);
    });
  }
  function toggleModelMenu() {
    var menu = $("model-menu");
    if (!menu) return;
    var open = menu.classList.contains("hidden");
    menu.classList.toggle("hidden", !open);
    if ($("model-btn")) $("model-btn").setAttribute("aria-expanded", open ? "true" : "false");
  }
  function closeModelMenu() {
    var menu = $("model-menu");
    if (menu) menu.classList.add("hidden");
    if ($("model-btn")) $("model-btn").setAttribute("aria-expanded", "false");
  }
  async function loadModels(sid) {
    if (!state.token) return;
    try {
      var args = {};
      if (sid) args.session_id = sid;
      var text = await tool("yy_llm_list", args);
      var r = JSON.parse(text || "{}");
      models = r.models || [];
      modelCur = r.current || "";
      if (!modelCur) {
        for (var i = 0; i < models.length; i++) {
          if (models[i].active) { modelCur = models[i].id; break; }
        }
      }
      modelErr = "";
    } catch (e) {
      models = []; modelCur = ""; modelErr = e.message;
    }
    renderModelPill(); renderModelMenu(); renderSettingsModels();
  }
  async function pickModel(id) {
    closeModelMenu();
    if (!id || id === modelCur) return;
    var args = { model_id: id };
    if (currentSession) args.session_id = currentSession;
    try {
      await tool("yy_llm_pick", args);
    } catch (e) {
      showToast("切换模型失败：" + e.message);
      return;
    }
    var label = id;
    models.forEach(function (m) {
      m.active = m.id === id;
      if (m.id === id) label = modelLabelOf(m) || label;
    });
    modelCur = id;
    renderModelPill(); renderModelMenu(); renderSettingsModels();
    showToast("已切换到 " + label + "（下一回合生效）");
  }

  // ---- Usage page: real aggregate from yy_usage; an older desktop that
  // lacks the tool keeps the explanatory note and never sees an estimate.
  function resetUsage() {
    usageSeq++;
    usage = null;
    usageErr = "";
    renderUsage();
  }
  async function loadUsage() {
    if (!state.token || !hasCap("yy_usage")) { renderUsage(); return; }
    var seq = ++usageSeq;
    usageErr = "";
    try {
      var text = await tool("yy_usage", {});
      if (seq !== usageSeq) return;
      usage = parseUsageResult(text);
    } catch (e) {
      if (seq !== usageSeq) return;
      usage = null;
      usageErr = e.message || "error";
    }
    renderUsage();
  }
  function noteNode(kind, title, text, warn) {
    var note = el("div", "snote" + (warn ? " warn" : ""));
    note.appendChild(icon(kind, "sm"));
    var body = el("div");
    if (title) body.appendChild(el("b", "", title));
    if (text) body.appendChild(document.createTextNode(text));
    note.appendChild(body);
    return note;
  }
  function renderUsage() {
    var box = $("usage-body");
    if (!box) return;
    clear(box);
    if (!hasCap("yy_usage")) {
      box.appendChild(noteNode("help", "尚未接入时保留说明。",
        "旧版桌面端未提供 yy_usage；本页不展示估算数字，也不显示占位 0。", false));
      return;
    }
    if (usageErr) {
      box.appendChild(noteNode("alert", "读取用量失败。",
        usageErr + "；请确认桌面端已连接并为本设备开启读取权限。", true));
      return;
    }
    if (!usage) {
      box.appendChild(el("div", "mm-empty", "正在读取远程工作区用量…"));
      return;
    }
    if (!usageHasData(usage)) {
      box.appendChild(el("div", "mm-empty", "远程工作区还没有可统计的用量。"));
      box.appendChild(noteNode("help", "", "仅统计远程工作区内的会话；本地会话与 side 会话不计入。", false));
      return;
    }
    var card = el("div", "set-card");
    usageLines(usage).forEach(function (line) {
      var row = el("div", "set-row");
      var left = el("div", "sl");
      left.appendChild(el("b", "", line.label));
      row.appendChild(left);
      var right = el("div", "sr");
      right.appendChild(el("span", "tnum", line.value));
      row.appendChild(right);
      card.appendChild(row);
    });
    box.appendChild(card);
    usageNotes(usage).forEach(function (n) {
      box.appendChild(noteNode("alert", "", n, true));
    });
  }

  // ---- Settings modal: local appearance, read-only device/model/security,
  // usage marked as not yet wired.
  function activateSettingsTab(tab) {
    settingsTab = tab;
    Array.prototype.forEach.call(document.querySelectorAll("#settings-modal .snav-item"), function (b) {
      b.classList.toggle("on", b.dataset.tab === tab);
    });
    Array.prototype.forEach.call(document.querySelectorAll("#settings-modal .spane"), function (p) {
      p.classList.toggle("on", p.dataset.pane === tab);
    });
  }
  function filterSettings(q) {
    var query = normalizeQuery(q);
    var panes = document.querySelectorAll("#settings-modal .spane");
    if (!query) {
      Array.prototype.forEach.call(panes, function (p) {
        p.classList.remove("hidden");
        Array.prototype.forEach.call(p.children, function (c) { c.classList.remove("hidden"); });
      });
      activateSettingsTab(settingsTab);
      return;
    }
    Array.prototype.forEach.call(panes, function (p) {
      var hits = 0;
      Array.prototype.forEach.call(p.children, function (c) {
        var m = (c.textContent || "").toLowerCase().indexOf(query) >= 0;
        c.classList.toggle("hidden", !m);
        if (m) hits++;
      });
      var on = hits > 0;
      p.classList.toggle("on", on);
      p.classList.toggle("hidden", !on);
    });
  }
  function openSettings(tab) {
    if (!state.token) return;
    themeBeforeSettings = themePref;
    settingsTab = tab || "general";
    if ($("settings-search")) $("settings-search").value = "";
    Array.prototype.forEach.call(document.querySelectorAll("#settings-modal .spane"), function (p) {
      p.classList.remove("hidden");
      Array.prototype.forEach.call(p.children, function (c) { c.classList.remove("hidden"); });
    });
    activateSettingsTab(settingsTab);
    renderDevice();
    renderSettingsModels();
    if (settingsTab === "usage") loadUsage(); else renderUsage();
    closeWsPop(); closeModelMenu(); closeSide();
    $("settings-modal").classList.remove("hidden");
  }
  function closeSettings(saveChanges) {
    $("settings-modal").classList.add("hidden");
    if (saveChanges) {
      try { store.setItem(THEME_KEY, themePref); } catch (e) {}
      showToast("已保存（仅本设备）");
    } else if (themeBeforeSettings) {
      themePref = themeBeforeSettings;
      applyTheme();
    }
    themeBeforeSettings = null;
    if ($("settings-search")) $("settings-search").value = "";
    filterSettings("");
  }

  // ---- Workspace popover (read-only) and inspector tabs.
  function resetWs() {
    wsSeq++;
    wsGit = null;
    wsTree = null;
    wsTreeKids = {};
    wsTreeOpen = {};
    wsTreeTrunc = {};
    wsErr = "";
    renderWs();
  }
  async function loadWorkspace() {
    if (!state.token) return;
    var wantGit = hasCap("yy_ws_git");
    var wantTree = hasCap("yy_ws_tree");
    if (!wantGit && !wantTree) { renderWs(); return; }
    var seq = ++wsSeq;
    wsErr = "";
    var git = null, tree = null, err = "";
    if (wantGit) {
      try { git = parseWsGit(await tool("yy_ws_git", {})); } catch (e) { err = e.message || "error"; }
    }
    if (seq !== wsSeq) return;
    if (wantTree) {
      try {
        var res = parseWsTree(await tool("yy_ws_tree", { depth: 1 }));
        tree = res;
        wsTreeKids = { "": res.entries };
        wsTreeOpen = {};
        wsTreeTrunc = { "": res.truncated };
      } catch (e) {
        if (!err) err = e.message || "error";
      }
    }
    if (seq !== wsSeq) return;
    wsGit = git;
    wsTree = tree;
    wsErr = err;
    renderWs();
  }
  async function loadWsFolder(path) {
    var seq = wsSeq;
    try {
      var res = parseWsTree(await tool("yy_ws_tree", { path: path, depth: 1 }));
      if (seq !== wsSeq) return;
      wsTreeKids[path] = res.entries;
      wsTreeTrunc[path] = res.truncated;
    } catch (e) {
      if (seq !== wsSeq) return;
      wsErr = e.message || "error";
    }
    renderWs();
  }
  function renderWsKids(box, parent, level) {
    (wsTreeKids[parent] || []).forEach(function (e) {
      var name = e.path.split("/").pop();
      var row = el("div", "ws-row ws-d" + Math.min(4, level) + (e.dir ? " dir" : ""));
      if (e.dir) row.appendChild(icon("folder", "xs"));
      else row.appendChild(el("span", "ws-dot"));
      row.appendChild(el("span", "ws-name", name));
      if (e.dir) {
        var open = !!wsTreeOpen[e.path];
        row.appendChild(el("span", "ws-arrow", open ? "▾" : "▸"));
        row.addEventListener("click", function () {
          if (wsTreeOpen[e.path]) {
            wsTreeOpen[e.path] = false;
            renderWs();
            return;
          }
          wsTreeOpen[e.path] = true;
          if (wsTreeKids[e.path]) renderWs();
          else loadWsFolder(e.path);
        });
      }
      box.appendChild(row);
      if (e.dir && wsTreeOpen[e.path] && wsTreeKids[e.path]) renderWsKids(box, e.path, level + 1);
    });
  }
  function renderWs() {
    var gitBox = $("ws-git"), treeBox = $("ws-tree"), noteEl = $("ws-tree-note");
    if (!gitBox || !treeBox) return;
    clear(gitBox); clear(treeBox);
    if (noteEl) noteEl.textContent = "";
    var wantGit = hasCap("yy_ws_git"), wantTree = hasCap("yy_ws_tree");
    var sec = gitBox.parentNode;
    if (!wantGit && !wantTree) {
      if (sec && sec.classList.contains("ws-read")) sec.classList.add("hidden");
      return;
    }
    if (sec && sec.classList.contains("ws-read")) sec.classList.remove("hidden");
    if (wantGit) {
      if (wsErr && !wsGit) {
        gitBox.appendChild(el("div", "mm-empty", "读取 Git 状态失败：" + wsErr));
      } else if (!wsGit) {
        gitBox.appendChild(el("div", "mm-empty", "正在读取 Git 状态…"));
      } else if (!wsGit.isRepo) {
        gitBox.appendChild(el("div", "mm-empty", "不是 git 仓库"));
      } else {
        var dl = el("dl", "kv ws-kv");
        wsGitLines(wsGit).forEach(function (line) {
          dl.appendChild(el("dt", "", line.label));
          dl.appendChild(el("dd", "", line.value));
        });
        gitBox.appendChild(dl);
      }
    }
    if (wantTree) {
      if (wsErr && !wsTree) {
        treeBox.appendChild(el("div", "mm-empty", "读取文件树失败：" + wsErr));
      } else if (!wsTree) {
        treeBox.appendChild(el("div", "mm-empty", "正在读取文件树…"));
      } else if (!wsTree.entries.length) {
        treeBox.appendChild(el("div", "mm-empty", "工作区为空或没有可显示的条目。"));
      } else {
        renderWsKids(treeBox, "", 1);
      }
      var trunc = false;
      Object.keys(wsTreeTrunc).forEach(function (k) { if (wsTreeTrunc[k]) trunc = true; });
      if (noteEl && trunc) noteEl.textContent = "仅显示部分条目";
    }
  }
  function toggleWsPop() {
    var pop = $("ws-pop");
    if (!pop) return;
    var open = pop.classList.contains("hidden");
    pop.classList.toggle("hidden", !open);
    if ($("ws-btn")) $("ws-btn").classList.toggle("on", open);
    syncScrim();
    if (open) loadWorkspace();
  }
  function closeWsPop() {
    var pop = $("ws-pop");
    if (pop) pop.classList.add("hidden");
    if ($("ws-btn")) $("ws-btn").classList.remove("on");
    syncScrim();
  }
  function activateInspectorTab(tab) {
    Array.prototype.forEach.call(document.querySelectorAll("#inspector .itab"), function (b) {
      b.classList.toggle("on", b.dataset.itab === tab);
    });
    if ($("ipane-artifacts")) $("ipane-artifacts").classList.toggle("hidden", tab !== "artifacts");
    if ($("ipane-workspace")) $("ipane-workspace").classList.toggle("hidden", tab !== "workspace");
  }

  async function showScreen() {
    var box = $("screen-box"), img = $("screen-img");
    setHint("正在截取桌面…");
    try {
      var r = JSON.parse(await tool("yy_screen", {}));
      img.src = "data:image/png;base64," + r.png_base64;
      img.alt = "桌面截图 " + r.width + "x" + r.height;
      $("screen-cap").textContent = "桌面 " + (r.orig_width || r.width) + "×" + (r.orig_height || r.height) +
        (r.width !== r.orig_width ? "（截图缩放到 " + r.width + "×" + r.height + "）" : "");
      box.classList.remove("hidden");
      setHint("");
    } catch (e) { setHint("看桌面需要桌面端为这台设备开启「桌面控制」：" + e.message); }
  }

  async function revokeSelf() {
    if (!confirm("移除本设备？移除后这台手机需要重新配对。")) return;
    try {
      var res = await fetch("/devices/" + encodeURIComponent(state.deviceId), { method: "DELETE", headers: authHeaders() });
      if (!res.ok) throw new Error("HTTP " + res.status);
      logout("本设备已移除。");
    } catch (e) { showToast("移除失败：" + e.message); }
  }

  function copyChat() {
    var inner = $("messages").querySelector(".thread-inner");
    if (!inner) { showToast("还没有可复制的内容"); return; }
    var parts = [];
    Array.prototype.forEach.call(inner.children, function (n) {
      if (n.classList.contains("thread-empty")) return;
      var text = (n.textContent || "").trim();
      if (!text) return;
      parts.push(n.classList.contains("umsg") ? ("你：" + text) : text);
    });
    var all = parts.join("\n\n");
    if (!all) { showToast("还没有可复制的内容"); return; }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(all).then(function () { showToast("已复制对话"); }, function () { showToast("复制失败，请手动选择文本"); });
    } else {
      showToast("复制失败，请手动选择文本");
    }
  }

  // ---- Wiring.
  if ($("pair-btn")) $("pair-btn").addEventListener("click", pair);
  if ($("pair-code")) $("pair-code").addEventListener("keydown", function (e) { if (e.key === "Enter") pair(); });
  if ($("pair-name")) $("pair-name").addEventListener("keydown", function (e) { if (e.key === "Enter") pair(); });
  if ($("theme-btn")) $("theme-btn").addEventListener("click", cycleTheme);
  if ($("settings-btn")) $("settings-btn").addEventListener("click", function () { openSettings("general"); });
  if ($("device-btn")) $("device-btn").addEventListener("click", function () { openSettings("general"); });
  if ($("settings-cancel")) $("settings-cancel").addEventListener("click", function () { closeSettings(false); });
  if ($("settings-save")) $("settings-save").addEventListener("click", function () { closeSettings(true); });
  if ($("settings-search")) $("settings-search").addEventListener("input", function () { filterSettings(this.value); });
  Array.prototype.forEach.call(document.querySelectorAll("#settings-modal .snav-item"), function (b) {
    b.addEventListener("click", function () {
      if ($("settings-search")) $("settings-search").value = "";
      filterSettings("");
      activateSettingsTab(b.dataset.tab);
      if (b.dataset.tab === "usage") loadUsage();
    });
  });
  Array.prototype.forEach.call(document.querySelectorAll("#set-theme button"), function (b) {
    b.addEventListener("click", function () { setThemePref(b.dataset.setTheme, false); });
  });
  if ($("revoke-btn")) $("revoke-btn").addEventListener("click", revokeSelf);
  if ($("new-chat")) $("new-chat").addEventListener("click", newChat);
  if ($("session-search")) $("session-search").addEventListener("input", scheduleSearch);
  if ($("side-toggle")) $("side-toggle").addEventListener("click", function () {
    if ($("app").classList.contains("side-open")) closeSide(); else openSide();
  });
  if ($("ws-btn")) $("ws-btn").addEventListener("click", toggleWsPop);
  if ($("screen-btn")) $("screen-btn").addEventListener("click", showScreen);
  if ($("screen-close")) $("screen-close").addEventListener("click", function () { $("screen-box").classList.add("hidden"); });
  if ($("composer")) $("composer").addEventListener("submit", sendPrompt);
  if ($("send-btn")) $("send-btn").addEventListener("click", function (e) {
    if (!canStop()) return;
    e.preventDefault();
    stopTurn();
  });
  if ($("copy-chat")) $("copy-chat").addEventListener("click", copyChat);
  if ($("model-btn")) $("model-btn").addEventListener("click", toggleModelMenu);
  Array.prototype.forEach.call(document.querySelectorAll("#inspector .itab"), function (b) {
    b.addEventListener("click", function () { activateInspectorTab(b.dataset.itab); });
  });
  if ($("ctx-file")) $("ctx-file").addEventListener("click", function () {
    var p = $("prompt"); if (!p) return;
    p.value = p.value + "@"; p.focus();
  });
  if ($("ctx-cmd")) $("ctx-cmd").addEventListener("click", function () {
    var p = $("prompt"); if (!p) return;
    p.value = "/" + p.value; p.focus();
  });
  if ($("scrim")) $("scrim").addEventListener("click", function () {
    closeWsPop(); closeSide(); closeModelMenu();
  });

  document.addEventListener("click", function (e) {
    var wrap = document.querySelector(".model-wrap");
    if (wrap && !wrap.contains(e.target)) closeModelMenu();
    var pop = $("ws-pop"), btn = $("ws-btn");
    if (pop && btn && !pop.classList.contains("hidden") && !pop.contains(e.target) && !btn.contains(e.target)) closeWsPop();
  });

  document.addEventListener("keydown", function (e) {
    var k = (e.key || "").toLowerCase();
    if (k === "escape") {
      if (!$("settings-modal").classList.contains("hidden")) { closeSettings(false); e.preventDefault(); return; }
      if (!$("ws-pop").classList.contains("hidden")) { closeWsPop(); e.preventDefault(); return; }
      if (!$("model-menu").classList.contains("hidden")) { closeModelMenu(); e.preventDefault(); return; }
      if ($("app").classList.contains("side-open")) { closeSide(); e.preventDefault(); return; }
      return;
    }
    var mod = (e.ctrlKey || e.metaKey) && !e.altKey;
    if (!mod || !state.token) return;
    if (!e.shiftKey && k === "n") {
      e.preventDefault();
      newChat();
      return;
    }
    if (e.shiftKey && k === "f") {
      e.preventDefault();
      openSide();
      var s = $("session-search");
      if (s) { s.focus(); s.select(); }
      return;
    }
    if (!e.shiftKey && (k === "," || e.code === "Comma")) {
      e.preventDefault();
      openSettings("general");
    }
  });

  // ---- Boot.
  applyTheme();
  renderDevice();
  renderArtifacts();
  try {
    var mq = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)");
    if (mq && mq.addEventListener) {
      mq.addEventListener("change", function (ev) {
        systemDark = !!ev.matches;
        if (themePref === "system") applyTheme();
      });
    }
  } catch (e) {}
  if (state.token && state.deviceId) {
    show("chat");
    currentTitle = "新对话";
    resetThreadChrome();
    clearThread(); emptyThread();
    updateStatus();
    loadSessions();
    loadModels("");
    loadCaps();
  } else {
    show("pair");
    updateStatus();
  }
})();
