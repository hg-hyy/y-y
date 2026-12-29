(function () {
  "use strict";
  var store = window.localStorage;
  var KEY = "yy_remote_v1";
  var state = { token: "", deviceId: "", name: "" };
  try { Object.assign(state, JSON.parse(store.getItem(KEY) || "{}")); } catch (e) {}

  var $ = function (id) { return document.getElementById(id); };
  var views = ["pair", "sessions", "chat", "device"];
  var currentSession = "";
  var currentTitle = "";
  var mcpSession = null;
  var mcpReady = null;
  var mcpId = 0;
  var pollToken = 0;
  var streamAbort = null;
  var sessionAbort = null;
  var myTurns = {};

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
  function save() { store.setItem(KEY, JSON.stringify(state)); }

  function show(name) {
    views.forEach(function (v) { $("view-" + v).classList.toggle("hidden", v !== name); });
    Array.prototype.forEach.call(document.querySelectorAll("nav button"), function (b) {
      b.classList.toggle("active", b.dataset.tab === name);
    });
    if (name === "sessions") loadSessions();
    if (name === "device") $("device-line").textContent = state.name + " · " + state.deviceId;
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

  function logout(msg) {
    // Keep the phone's key and name so pairing again is recognised as the
    // same device (the desktop updates its card instead of adding one).
    state = { token: "", deviceId: "", name: state.name || "", privJwk: state.privJwk || null, pub: state.pub || "" };
    store.removeItem(KEY);
    mcpSession = null; mcpReady = null;
    $("pair-msg").textContent = msg || "";
    show("pair");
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
      show("sessions");
    } catch (e) { msg.textContent = "配对失败：" + e.message; }
  }

  async function loadSessions() {
    var list = $("session-list");
    list.textContent = "";
    try {
      var text = await tool("yy_list_sessions", {});
      if (!text || text.indexOf("No chats") === 0) {
        var li = document.createElement("li");
        li.className = "muted"; li.textContent = "远程工作区里还没有会话。";
        list.appendChild(li);
        return;
      }
      text.split("\n").forEach(function (line) {
        var parts = line.split("\t");
        if (parts.length < 2) return;
        var li = document.createElement("li");
        var btn = document.createElement("button");
        var t = document.createElement("div"); t.className = "title"; t.textContent = parts[1];
        var m = document.createElement("div"); m.className = "muted"; m.textContent = (parts[2] || "") + " · " + (parts[3] || "");
        btn.appendChild(t); btn.appendChild(m);
        btn.addEventListener("click", function () { openSession(parts[0], parts[1]); });
        li.appendChild(btn); list.appendChild(li);
      });
    } catch (e) { $("conn").textContent = e.message; }
  }

  function bubble(cls, text, markdown) {
    var d = document.createElement("div");
    d.className = "msg " + cls;
    if (markdown) {
      d.classList.add("md");
      setMarkdown(d, text || "");
    } else if (text) {
      d.textContent = text;
    }
    $("messages").appendChild(d);
    $("messages").scrollTop = $("messages").scrollHeight;
    return d;
  }

  // setMarkdown redraws an assistant bubble from its full text; markdown.js
  // builds the nodes (no innerHTML), so the page CSP stays unchanged.
  function setMarkdown(el, text) {
    el.textContent = "";
    renderMarkdown(document, el, text || "");
  }

  function stopSessionFollow() {
    pollToken++;
    if (sessionAbort) { try { sessionAbort.abort(); } catch (e) {} sessionAbort = null; }
  }

  // Session text parsing and display filters live in session.js; assistant
  // replies are rendered as Markdown by markdown.js.

  async function openSession(id, title) {
    stopSessionFollow();
    currentSession = id; currentTitle = title || "对话";
    $("chat-title").textContent = currentTitle;
    $("messages").textContent = ""; $("pending").textContent = "";
    $("chat-msg").textContent = "";
    show("chat");
    try {
      var text = await tool("yy_read_session", { id: id, limit: 30 });
      parseSessionText(text).forEach(function (m) {
        if (m.role === "user") {
          var body = cleanUserText(m.text);
          if (body) bubble("mine", body);
        } else {
          var reply = cleanAssistantText(m.text);
          if (reply) bubble("yy", reply, true);
        }
      });
    } catch (e) { $("chat-msg").textContent = e.message; }
    followSession(id, pollToken);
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
            if (ev.type === "turn_done") {
              var last = $("messages").lastElementChild;
              if (last && last.classList.contains("streaming")) last.classList.remove("streaming");
              $("chat-msg").textContent = "";
            }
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

  function removeCard(id) {
    var el = document.getElementById(id);
    if (el) el.remove();
  }

  function isMine(ev) { return !!(ev.turn && myTurns[ev.turn]); }

  function handleEvent(ev) {
    if (ev.type === "user_message") {
      var ut = cleanUserText(ev.text || "");
      var lastMine = $("messages").lastElementChild;
      if (ut && !(lastMine && lastMine.classList.contains("mine") && lastMine.textContent === ut)) {
        bubble("mine", ut);
      }
      $("chat-msg").textContent = "yy 正在处理…";
    } else if (ev.type === "text_delta") {
      var last = $("messages").lastElementChild;
      if (!last || !last.classList.contains("streaming")) last = bubble("yy streaming", "", true);
      setMarkdown(last, ev.text || "");
    } else if (ev.type === "text_reset") {
      var l2 = $("messages").lastElementChild;
      if (l2 && l2.classList.contains("streaming")) {
        if (l2.classList.contains("md")) setMarkdown(l2, "");
        else l2.textContent = "";
      }
    } else if (ev.type === "tool_call") {
      var st = bubble("tool", "· " + (ev.lead || ev.tool || "") + " " + (ev.strong || "") + " " + (ev.tail || ""));
      st.classList.remove("streaming");
      var last2 = $("messages").lastElementChild;
      if (last2 && last2.classList.contains("streaming")) last2.classList.remove("streaming");
    } else if (ev.type === "approval_request") {
      var card = document.createElement("div");
      card.className = "card"; card.id = "card-" + ev.approval_id;
      var name = document.createElement("div"); name.className = "name"; name.textContent = "yy 请求批准 · " + ev.tool;
      var sum = document.createElement("div"); sum.textContent = ev.summary || "";
      var imp = document.createElement("div"); imp.className = "muted"; imp.textContent = ev.impact || "";
      var note = document.createElement("div"); note.className = "muted";
      note.textContent = "远程审批没有「记住允许」" + (ev.expires_in ? " · " + ev.expires_in + " 秒后自动拒绝" : "");
      if (isMine(ev)) {
        var actions = document.createElement("div"); actions.className = "actions";
        var deny = document.createElement("button"); deny.textContent = "拒绝"; deny.className = "danger";
        var allow = document.createElement("button"); allow.textContent = "允许一次"; allow.className = "primary";
        deny.addEventListener("click", function () { answerApproval(ev.approval_id, false, card); });
        allow.addEventListener("click", function () { answerApproval(ev.approval_id, true, card); });
        actions.appendChild(deny); actions.appendChild(allow);
        card.appendChild(name); card.appendChild(sum); card.appendChild(imp); card.appendChild(note); card.appendChild(actions);
      } else {
        note.textContent = "等待发起这条任务的设备审批（只读跟随）";
        card.appendChild(name); card.appendChild(sum); card.appendChild(imp); card.appendChild(note);
      }
      $("pending").appendChild(card);
    } else if (ev.type === "approval_answer") {
      removeCard("card-" + ev.approval_id);
    } else if (ev.type === "ask_user_request") {
      var q = document.createElement("div");
      q.className = "card"; q.id = "card-" + ev.ask_id;
      var qn = document.createElement("div"); qn.className = "name"; qn.textContent = "yy 提问";
      var qt = document.createElement("div"); qt.textContent = ev.question || "";
      q.appendChild(qn); q.appendChild(qt);
      var picked = [];
      var mineQ = isMine(ev);
      var submitQ = function (text) {
        var parts = picked.slice();
        if (text) parts.push(text);
        if (!parts.length || !mineQ) return;
        answerQuestion(ev.ask_id, parts.join("、"), q);
      };
      if (ev.options && ev.options.length) {
        var opts = document.createElement("div"); opts.className = "options";
        ev.options.forEach(function (o) {
          var b = document.createElement("button"); b.textContent = o;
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
        q.appendChild(opts);
      }
      if (!mineQ) {
        var ro = document.createElement("div"); ro.className = "muted"; ro.textContent = "等待发起这条任务的设备回答（只读跟随）";
        q.appendChild(ro);
        $("pending").appendChild(q);
        return;
      }
      if (ev.multi) {
        var hint = document.createElement("div"); hint.className = "muted"; hint.textContent = "可多选，然后点「回答」。";
        q.appendChild(hint);
      }
      var form = document.createElement("form"); form.className = "row";
      var inp = document.createElement("input"); inp.placeholder = "自定义回答…";
      var send = document.createElement("button"); send.type = "submit"; send.className = "primary"; send.textContent = "回答";
      form.appendChild(inp); form.appendChild(send);
      form.addEventListener("submit", function (e) { e.preventDefault(); submitQ(inp.value.trim()); });
      q.appendChild(form);
      $("pending").appendChild(q);
    } else if (ev.type === "ask_user_answer") {
      removeCard("card-" + ev.ask_id);
    } else if (ev.type === "reset") {
      openSession(currentSession, currentTitle);
    } else if (ev.type === "error") {
      bubble("tool", "错误：" + (ev.error || ""));
    }
  }

  async function answerApproval(id, allow, card) {
    card.querySelectorAll("button").forEach(function (b) { b.disabled = true; });
    try { await tool("yy_approve", { approval_id: id, allow: allow }); card.remove(); }
    catch (e) { $("chat-msg").textContent = e.message; card.querySelectorAll("button").forEach(function (b) { b.disabled = false; }); }
  }
  async function answerQuestion(id, answer, card) {
    try { await tool("yy_answer", { ask_id: id, answer: answer }); card.remove(); }
    catch (e) { $("chat-msg").textContent = e.message; }
  }

  function turnFinished() {
    var last = $("messages").lastElementChild;
    if (last && last.classList.contains("streaming")) last.classList.remove("streaming");
    $("chat-msg").textContent = "";
  }

  async function pollTurn(turnId, since, token) {
    for (;;) {
      if (token !== pollToken) return;
      var page;
      try { page = JSON.parse(await tool("yy_turn", { turn_id: turnId, since: since })); }
      catch (e) { $("chat-msg").textContent = e.message; return; }
      if (page.reset) await openSession(currentSession, currentTitle);
      (page.events || []).forEach(handleEvent);
      since = page.next || since;
      if (page.done) { turnFinished(); return; }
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
        var reader = res.body.getReader(), dec = new TextDecoder(), buf = "", done = false;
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
            if (ev.type === "turn_done") { done = true; break; }
          }
        }
        if (done || token !== pollToken) { turnFinished(); return; }
      } catch (e) {
        if (token !== pollToken) return;
        failures++;
        if (failures >= 3) {
          $("chat-msg").textContent = "实时连接中断，改为轮询…";
          return pollTurn(turnId, since, token);
        }
      }
      await sleep(1200);
    }
  }

  async function sendPrompt(e) {
    e.preventDefault();
    var input = $("prompt"), text = input.value.trim();
    if (!text) return;
    input.value = "";
    bubble("mine", text);
    $("chat-msg").textContent = "yy 正在处理…";
    var cid = "c" + Date.now() + "-" + randHex(4);
    try {
      var r = JSON.parse(await tool("yy_ask", { prompt: text, session_id: currentSession, client_msg_id: cid }));
      myTurns[r.turn_id] = true;
      pollToken++;
      if (!currentSession) {
        currentSession = r.session_id;
        followSession(r.session_id, pollToken);
      }
      if (r.queued) $("chat-msg").textContent = "这条消息排队中，等当前任务结束就会开始…";
      followTurn(r.turn_id, 0, pollToken);
    } catch (err) { $("chat-msg").textContent = err.message; }
  }

  async function showScreen() {
    var box = $("screen-box"), img = $("screen-img");
    $("chat-msg").textContent = "正在截取桌面…";
    try {
      var r = JSON.parse(await tool("yy_screen", {}));
      img.src = "data:image/png;base64," + r.png_base64;
      img.alt = "桌面截图 " + r.width + "x" + r.height;
      $("screen-cap").textContent = "桌面 " + (r.orig_width || r.width) + "×" + (r.orig_height || r.height) +
        (r.width !== r.orig_width ? "（截图缩放到 " + r.width + "×" + r.height + "）" : "");
      box.classList.remove("hidden");
      $("chat-msg").textContent = "";
    } catch (e) { $("chat-msg").textContent = "看桌面需要桌面端为这台设备开启「桌面控制」：" + e.message; }
  }

  async function revokeSelf() {
    if (!confirm("移除本设备？移除后这台手机需要重新配对。")) return;
    try {
      var res = await fetch("/devices/" + encodeURIComponent(state.deviceId), { method: "DELETE", headers: authHeaders() });
      if (!res.ok) throw new Error("HTTP " + res.status);
      logout("本设备已移除。");
    } catch (e) { $("device-line").textContent = "移除失败：" + e.message; }
  }

  $("pair-btn").addEventListener("click", pair);
  $("refresh-sessions").addEventListener("click", loadSessions);
  $("back-sessions").addEventListener("click", function () {
    stopSessionFollow();
    if (streamAbort) { try { streamAbort.abort(); } catch (e) {} streamAbort = null; }
    show("sessions");
  });
  $("screen-btn").addEventListener("click", showScreen);
  $("screen-close").addEventListener("click", function () { $("screen-box").classList.add("hidden"); });
  $("composer").addEventListener("submit", sendPrompt);
  $("revoke-btn").addEventListener("click", revokeSelf);
  Array.prototype.forEach.call(document.querySelectorAll("nav button"), function (b) {
    b.addEventListener("click", function () { if (!state.token) return; show(b.dataset.tab); });
  });

  if (state.token && state.deviceId) { show("sessions"); $("conn").textContent = "已配对"; }
  else { show("pair"); }
})();
