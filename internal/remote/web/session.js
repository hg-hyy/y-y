// Text filters for the phone page, kept in their own script so Go tests can
// run them in node and they match the desktop's display rules:
//
//   - parseSessionText: yy_read_session writes "role: text" per message and
//     keeps the message's newlines, so a message runs until the next role
//     line (internal/remoteclient.ParseMessages does the same).
//   - cleanUserText / cleanAssistantText / stripExpandedFiles: drop the
//     <context> block, harness notes, expanded @mention file blocks with yy's
//     [yy] note, compaction archive pointers and follow-up suggestions, as
//     transcript.UserText and shown.AssistantText do on the desktop and phone.
"use strict";

function parseSessionText(text) {
  var out = [];
  (text || "").split("\n").forEach(function (line) {
    var i = line.indexOf(": ");
    if (i >= 0) {
      var role = line.slice(0, i);
      if (role === "user" || role === "assistant" || role === "system" || role === "tool") {
        out.push({ role: role, text: line.slice(i + 2) });
        return;
      }
    }
    if (out.length) out[out.length - 1].text += "\n" + line;
  });
  return out;
}

// parseSessionsText reads yy_list_sessions' answer: one chat per line with
// tab-separated fields id, title, updated time, turn count and, on newer
// desktops, a one-line preview and the failed-turn count. A 4-column line
// from an older desktop parses with an empty preview and zero failures, so
// the card shows neither.
function parseSessionsText(text) {
  var out = [];
  var src = trimSpace(text || "");
  if (!src || src.indexOf("No chats") === 0) return out;
  src.split("\n").forEach(function (line) {
    if (!line) return;
    var parts = line.split("\t");
    if (parts.length < 2) return;
    var failed = 0;
    if (parts.length > 5) {
      var n = parseInt(parts[5], 10);
      if (isFinite(n) && n > 0) failed = n;
    }
    out.push({
      id: parts[0],
      title: parts[1],
      updated: parts[2] || "",
      turns: parts[3] || "",
      preview: parts.length > 4 ? parts[4] : "",
      failed: failed
    });
  });
  return out;
}

function trimRightSpace(s) { return (s || "").replace(/[ \t\r\n]+$/, ""); }
function trimSpace(s) { return (s || "").replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, ""); }

function trailingNote(s) {
  var mark = "\n\n[yy] ";
  var i = s.lastIndexOf(mark);
  if (i < 0 || s.slice(i + mark.length).indexOf("\n\n") >= 0) return -1;
  return i;
}
function cutLineAt(s, pos) {
  if (pos >= s.length) return null;
  var i = s.indexOf("\n", pos);
  if (i >= 0) return { line: s.slice(pos, i), next: i + 1 };
  return { line: s.slice(pos), next: s.length };
}
function isFileBlockHeader(line) {
  if (line.slice(0, 6) !== "File `" || line.slice(-2) !== "`:") return false;
  var n = 0;
  for (var i = 0; i < line.length; i++) if (line.charAt(i) === "`") n++;
  return n === 2 && line.length > "File ``:".length;
}
function isFileBlockFence(line) {
  if (line.slice(0, 3) !== "```") return false;
  return !/[` \t\r\n]/.test(line.slice(3));
}
function fileBlocksToEnd(s, pos) {
  var h = cutLineAt(s, pos);
  if (!h || !isFileBlockHeader(h.line)) return false;
  var f = cutLineAt(s, h.next);
  if (!f || !isFileBlockFence(f.line)) return false;
  for (var i = f.next; i < s.length; i++) {
    if (s.charAt(i) !== "\n" || s.slice(i, i + 4) !== "\n```") continue;
    var end = i + 4;
    if (end === s.length) return true;
    if (s.slice(end, end + 2) === "\n\n" && fileBlocksToEnd(s, end + 2)) return true;
  }
  return false;
}

function stripExpandedFiles(text) {
  var s = trimRightSpace(text);
  var body = s;
  var note = trailingNote(s);
  if (note >= 0) {
    var b = trimRightSpace(s.slice(0, note));
    if (b.slice(-3) === "```") body = b;
  }
  if (body.slice(-3) !== "```") return text;
  var start = -1;
  for (var i = 0; i < body.length; i++) {
    if (i > 0 && body.charAt(i - 1) !== "\n") continue;
    if (body.slice(i, i + 6) !== "File `") continue;
    if (fileBlocksToEnd(body, i)) { start = i; break; }
  }
  if (start < 0) return body !== s ? body : text;
  return trimRightSpace(body.slice(0, start));
}

function cleanUserText(t) {
  t = trimSpace(t);
  if (!t || t.indexOf("[harness] ") === 0) return "";
  if (t.indexOf("<context>") === 0) {
    var end = t.indexOf("</context>");
    if (end < 0) return "";
    t = trimSpace(t.slice(end + "</context>".length));
  }
  return trimSpace(stripExpandedFiles(t));
}

function cleanAssistantText(t) {
  t = trimSpace(t);
  if (!t || t.indexOf("[Summary]") === 0) return "";
  for (;;) {
    var i = t.indexOf("<compaction_archives>");
    if (i < 0) break;
    var j = t.indexOf("</compaction_archives>", i);
    if (j < 0) { t = trimRightSpace(t.slice(0, i)); break; }
    t = t.slice(0, i) + t.slice(j + "</compaction_archives>".length);
  }
  var k = t.lastIndexOf("<!-- yy:follow-ups -->");
  if (k >= 0) t = trimRightSpace(t.slice(0, k));
  return trimSpace(t);
}

// ---- Session list, search, day grouping and theme (pure helpers) ----
//
// These back the web prototype's sidebar: title filtering, hit highlighting,
// day groups, status filters and the appearance preference. They are kept
// here, free of DOM access, so the node tests can run them directly.

function normalizeQuery(q) { return (q || "").trim().toLowerCase(); }

// filterSessions keeps the sessions matching the query (case-insensitive
// title match) and the state filter: "all", "running" or "waiting".
function filterSessions(list, query, filter) {
  var q = normalizeQuery(query);
  return (list || []).filter(function (s) {
    if (filter === "running" && s.state !== "running") return false;
    if (filter === "waiting" && s.state !== "waiting") return false;
    if (!q) return true;
    return (s.title || "").toLowerCase().indexOf(q) >= 0;
  });
}

// highlightParts splits text into runs, marking the case-insensitive
// occurrences of query so the view can wrap them in a highlight span
// without touching HTML strings.
function highlightParts(text, query) {
  text = text || "";
  var q = (query || "").trim();
  if (!q) return [{ text: text, hit: false }];
  var low = text.toLowerCase(), ql = q.toLowerCase(), out = [], i = 0;
  for (;;) {
    var j = low.indexOf(ql, i);
    if (j < 0) break;
    if (j > i) out.push({ text: text.slice(i, j), hit: false });
    out.push({ text: text.slice(j, j + q.length), hit: true });
    i = j + q.length;
  }
  if (i < text.length) out.push({ text: text.slice(i), hit: false });
  return out.length ? out : [{ text: text, hit: false }];
}

// parseSessionUpdated reads the desktop's "2006-01-02 15:04" stamp (also
// accepting seconds or a bare date) as a local Date, or null.
function parseSessionUpdated(s) {
  var m = /^(\d{4})-(\d{2})-(\d{2})(?:[ T](\d{2}):(\d{2})(?::(\d{2}))?)?/.exec((s || "").trim());
  if (!m) return null;
  return new Date(+m[1], +m[2] - 1, +m[3], +(m[4] || 0), +(m[5] || 0), +(m[6] || 0));
}

function sessionDayKey(s, now) {
  var d = parseSessionUpdated(s.updated);
  if (!d) return "";
  return d.getFullYear() + "-" + ("0" + (d.getMonth() + 1)).slice(-2) + "-" + ("0" + d.getDate()).slice(-2);
}

function dayKeyOf(d) {
  return d.getFullYear() + "-" + ("0" + (d.getMonth() + 1)).slice(-2) + "-" + ("0" + d.getDate()).slice(-2);
}

function dayLabelOf(key, now) {
  if (!key) return "更早";
  if (key === dayKeyOf(now)) return "今天";
  var y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (key === dayKeyOf(y)) return "昨天";
  return key.slice(5);
}

// groupSessionsByDay groups sessions by the day they were last updated:
// 今天 and 昨天 first, then newer days, and sessions without a readable
// stamp last under 更早; the desktop's order is kept inside a day.
function groupSessionsByDay(list, now) {
  now = now || new Date();
  var at = {}, groups = [];
  (list || []).forEach(function (s) {
    var key = sessionDayKey(s, now);
    if (!(key in at)) {
      at[key] = groups.length;
      groups.push({ key: key, label: dayLabelOf(key, now), items: [] });
    }
    groups[at[key]].items.push(s);
  });
  groups.sort(function (a, b) {
    if (a.key === "" || b.key === "") return a.key === "" ? 1 : -1;
    return a.key < b.key ? 1 : a.key > b.key ? -1 : 0;
  });
  return groups;
}

// toolSetFromList turns an MCP tools/list result into a name->true set.
// Missing or malformed input yields an empty set, which callers read as
// "not offered": newer entries stay hidden on an older desktop or when the
// capability check failed, without blocking the main flow.
function toolSetFromList(result) {
  var set = {};
  var tools = result && result.tools;
  if (!Array.isArray(tools)) return set;
  tools.forEach(function (t) {
    if (t && typeof t.name === "string" && t.name) set[t.name] = true;
  });
  return set;
}

// hasTool reports whether a capability set offers the named remote tool.
function hasTool(set, name) {
  return !!(set && set[name] === true);
}

// parseSearchResult reads yy_search_sessions' JSON answer, mirroring
// internal/remoteclient.ParseSearchResult: malformed entries are dropped so
// the content group stays hidden instead of failing the screen.
function parseSearchResult(text) {
  var out = { sessions: [], total: 0, skipped: 0, truncated: false };
  var src = trimSpace(text || "");
  if (!src) return out;
  var raw;
  try { raw = JSON.parse(src); } catch (e) { return out; }
  if (!raw || typeof raw !== "object") return out;
  out.skipped = typeof raw.skipped === "number" && raw.skipped > 0 ? raw.skipped : 0;
  out.truncated = raw.truncated === true;
  (Array.isArray(raw.sessions) ? raw.sessions : []).forEach(function (s) {
    if (!s || typeof s.id !== "string" || !s.id || !Array.isArray(s.hits) || !s.hits.length) return;
    var hits = [];
    s.hits.forEach(function (h) {
      if (!h || typeof h.snippet !== "string" || !h.snippet) return;
      var spans = [];
      (Array.isArray(h.spans) ? h.spans : []).forEach(function (sp) {
        if (!sp) return;
        var a = sp.start, b = sp.end;
        if (typeof a === "number" && typeof b === "number" && a >= 0 && b > a) spans.push({ start: a, end: b });
      });
      hits.push({
        turn: typeof h.turn === "number" ? h.turn : 0,
        reply: h.reply === true,
        artifact: h.artifact === true,
        archived: h.archived === true,
        snippet: h.snippet,
        spans: spans
      });
    });
    if (hits.length) out.sessions.push({ id: s.id, title: typeof s.title === "string" ? s.title : "", hits: hits });
  });
  var total = typeof raw.total === "number" ? raw.total : 0;
  if (total < 0) total = 0;
  if (total === 0) out.sessions.forEach(function (s) { total += s.hits.length; });
  out.total = total;
  return out;
}

// searchSpansParts splits a snippet into runs by the rune spans the desktop
// returns: Go indexes runes while JS strings index UTF-16 units, so the text
// is walked by code points. Invalid or overlapping spans are clamped/merged.
function searchSpansParts(text, spans) {
  text = text || "";
  var chars = Array.from(text), out = [], at = 0;
  var list = (spans || []).map(function (sp) {
    var a = Math.max(0, Math.min(chars.length, (sp && sp.start) || 0));
    var b = Math.max(0, Math.min(chars.length, (sp && sp.end) || 0));
    return { start: a, end: b };
  }).filter(function (sp) { return sp.end > sp.start; }).sort(function (a, b) {
    return a.start - b.start || a.end - b.end;
  });
  list.forEach(function (sp) {
    if (sp.start < at) sp.start = at;
    if (sp.end <= sp.start) return;
    if (sp.start > at) out.push({ text: chars.slice(at, sp.start).join(""), hit: false });
    out.push({ text: chars.slice(sp.start, sp.end).join(""), hit: true });
    at = sp.end;
  });
  if (at < chars.length) out.push({ text: chars.slice(at).join(""), hit: false });
  var merged = [];
  out.forEach(function (p) {
    if (!p.text) return;
    if (merged.length && merged[merged.length - 1].hit === p.hit) merged[merged.length - 1].text += p.text;
    else merged.push(p);
  });
  return merged.length ? merged : [{ text: text, hit: false }];
}

// contentHitItems flattens a parsed search result into one card per kept
// hit (with its chat id and title), keeping the desktop's order. The count
// is the desktop's total occurrence count, falling back to the kept hits.
function contentHitItems(result) {
  var items = [], kept = 0;
  (result && result.sessions ? result.sessions : []).forEach(function (s) {
    (s.hits || []).forEach(function (h) {
      kept++;
      items.push({
        sid: s.id,
        title: s.title || "",
        turn: h.turn || 0,
        reply: !!h.reply,
        artifact: !!h.artifact,
        archived: !!h.archived,
        snippet: h.snippet || "",
        spans: h.spans || []
      });
    });
  });
  var count = result && typeof result.total === "number" && result.total > 0 ? result.total : kept;
  return { total: count, items: items };
}

// resolveTheme turns the stored appearance preference into the theme the
// page paints: "system" follows the operating system's dark preference.
function resolveTheme(pref, systemDark) {
  if (pref === "light" || pref === "dark") return pref;
  return systemDark ? "dark" : "light";
}

// nextThemePref cycles the appearance: system -> light -> dark -> system,
// the same order as the phone app's appearance button.
function nextThemePref(pref) {
  if (pref === "system") return "light";
  if (pref === "light") return "dark";
  return "system";
}

// formatCount writes a non-negative integer with a comma every three digits:
// 1234567 -> 1,234,567.
function formatCount(n) {
  n = Math.max(0, Math.floor(Number(n) || 0));
  var s = String(n), out = "";
  while (s.length > 3) {
    out = "," + s.slice(-3) + out;
    s = s.slice(0, -3);
  }
  return s + out;
}

// parseUsageResult reads yy_usage's JSON answer with the same rules as the
// phone client: malformed or empty text yields the zero result (no chats),
// negative counts clamp to zero and cost_known is kept as a boolean so an
// unpriced model is never shown as a zero cost.
function parseUsageResult(text) {
  var out = {
    sessions: 0, turns: 0, inputTokens: 0, outputTokens: 0, cachedTokens: 0, reasoningTokens: 0,
    costMicros: 0, costKnown: false, elapsedMs: 0, truncated: false
  };
  if (!text || !String(text).trim()) return out;
  var raw;
  try { raw = JSON.parse(text); } catch (e) { return out; }
  if (!raw || typeof raw !== "object") return out;
  var num = function (v) {
    v = Number(v);
    return isFinite(v) && v > 0 ? Math.floor(v) : 0;
  };
  out.sessions = num(raw.sessions);
  out.turns = num(raw.turns);
  out.inputTokens = num(raw.input_tokens);
  out.outputTokens = num(raw.output_tokens);
  out.cachedTokens = num(raw.cached_tokens);
  out.reasoningTokens = num(raw.reasoning_tokens);
  out.costMicros = num(raw.cost_micros);
  out.costKnown = !!raw.cost_known;
  out.elapsedMs = num(raw.elapsed_ms);
  out.truncated = !!raw.truncated;
  return out;
}

// usageHasData reports whether a usage answer holds any real use; the page
// shows its empty state when it does not.
function usageHasData(u) {
  return !!(u && (u.sessions > 0 || u.turns > 0 || u.inputTokens > 0 || u.outputTokens > 0 ||
    u.cachedTokens > 0 || u.reasoningTokens > 0));
}

// formatUsageCost formats micro-dollars as the desktop usage page does.
function formatUsageCost(micros) {
  micros = Math.max(0, Math.floor(Number(micros) || 0));
  var usd = micros / 1e6;
  if (usd > 0 && usd < 0.01) return "$" + usd.toFixed(4);
  return "$" + usd.toFixed(2);
}

// formatUsageElapsed formats a duration in ms: 12s, 1m 05s, 1h 05m.
function formatUsageElapsed(ms) {
  ms = Math.max(0, Math.floor(Number(ms) || 0));
  var sec = Math.round(ms / 1000);
  if (sec < 60) return sec + "s";
  var min = Math.floor(sec / 60), rem = sec % 60;
  if (min < 60) return min + "m " + (rem < 10 ? "0" : "") + rem + "s";
  var hr = Math.floor(min / 60), m2 = min % 60;
  return hr + "h " + (m2 < 10 ? "0" : "") + m2 + "m";
}

// usageCostText names a cost without inventing a total: a mixed answer marks
// the unpriced part as 部分未知 and an all-unpriced one says 费用未知.
function usageCostText(u) {
  if (!u) return "";
  if (u.costKnown) return formatUsageCost(u.costMicros);
  if (u.costMicros > 0) return formatUsageCost(u.costMicros) + " + 部分未知";
  return "费用未知";
}

// usageLines builds the label/value rows of the usage summary.
function usageLines(u) {
  if (!usageHasData(u)) return [];
  var rows = [
    { label: "总 Token", value: formatCount(u.inputTokens + u.outputTokens) },
    { label: "输入 / 输出", value: formatCount(u.inputTokens) + " / " + formatCount(u.outputTokens) }
  ];
  if (u.reasoningTokens > 0) {
    rows.push({ label: "缓存 / 推理", value: formatCount(u.cachedTokens) + " / " + formatCount(u.reasoningTokens) });
  } else {
    rows.push({ label: "缓存", value: formatCount(u.cachedTokens) });
  }
  rows.push({ label: "费用", value: usageCostText(u) });
  rows.push({ label: "会话 / 回合", value: formatCount(u.sessions) + " 个会话 · " + formatCount(u.turns) + " 轮" });
  if (u.elapsedMs > 0) rows.push({ label: "耗时", value: formatUsageElapsed(u.elapsedMs) });
  return rows;
}

// usageNotes are the caveats under the summary: an unpriced model and a
// truncated scan are stated instead of hidden.
function usageNotes(u) {
  var out = [];
  if (!u || !usageHasData(u)) return out;
  if (!u.costKnown) out.push("部分模型未配置价格，费用仅统计已知价格的部分。");
  if (u.truncated) out.push("仅统计最近 90 天、最多 200 个会话的用量，其余未计入。");
  return out;
}

// parseWsTree reads yy_ws_tree's JSON answer; entries without a safe relative
// path are dropped so the page never renders a path outside the root.
function parseWsTree(text) {
  var out = { path: "", entries: [], depth: 0, truncated: false };
  if (!text || !String(text).trim()) return out;
  var raw;
  try { raw = JSON.parse(text); } catch (e) { return out; }
  if (!raw || typeof raw !== "object") return out;
  out.path = typeof raw.path === "string" ? raw.path : "";
  out.depth = Math.max(0, Math.floor(Number(raw.depth) || 0));
  out.truncated = !!raw.truncated;
  (Array.isArray(raw.entries) ? raw.entries : []).forEach(function (e) {
    if (!e || typeof e.path !== "string" || !safeRelPath(e.path)) return;
    out.entries.push({ path: e.path, dir: !!e.dir });
  });
  return out;
}

// safeRelPath reports whether p is a clean relative slash path inside the
// workspace root: no leading slash, backslash, drive letter or ".." segment.
function safeRelPath(p) {
  if (!p || p.charAt(0) === "/" || p.indexOf("\\") >= 0 || p.indexOf("\u0000") >= 0) return false;
  if (p.length >= 2 && p.charAt(1) === ":") return false;
  var parts = p.split("/");
  for (var i = 0; i < parts.length; i++) {
    if (!parts[i] || parts[i] === "." || parts[i] === "..") return false;
  }
  return true;
}

// parseWsGit reads yy_ws_git's JSON answer; malformed or empty text yields
// the not-a-repository empty state.
function parseWsGit(text) {
  var out = {
    isRepo: false, branch: "", dirty: 0, ahead: 0, behind: 0,
    commit: "", subject: "", at: "", detached: false, upstream: false
  };
  if (!text || !String(text).trim()) return out;
  var raw;
  try { raw = JSON.parse(text); } catch (e) { return out; }
  if (!raw || typeof raw !== "object") return out;
  var num = function (v) {
    v = Number(v);
    return isFinite(v) && v > 0 ? Math.floor(v) : 0;
  };
  out.isRepo = !!raw.is_repo;
  out.branch = typeof raw.branch === "string" ? raw.branch : "";
  out.dirty = num(raw.dirty);
  out.ahead = num(raw.ahead);
  out.behind = num(raw.behind);
  out.commit = typeof raw.commit === "string" ? raw.commit : "";
  out.subject = typeof raw.subject === "string" ? raw.subject : "";
  out.at = typeof raw.at === "string" ? raw.at : "";
  out.detached = !!raw.detached;
  out.upstream = !!raw.upstream;
  return out;
}

// wsGitLines builds the label/value rows of the read-only git summary.
function wsGitLines(g) {
  if (!g || !g.isRepo) return [];
  var rows = [
    { label: "分支", value: g.detached ? "分离 HEAD" : (g.branch || "—") },
    { label: "状态", value: g.dirty > 0 ? g.dirty + " 个未提交改动" : "工作区干净" }
  ];
  if (g.upstream) rows.push({ label: "同步", value: "领先 " + g.ahead + " · 落后 " + g.behind });
  if (g.commit) {
    var commit = g.commit;
    if (g.subject) commit += " · " + g.subject;
    if (g.at) commit += " · " + g.at.slice(0, 10);
    rows.push({ label: "最近提交", value: commit });
  }
  return rows;
}
