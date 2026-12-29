package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestWebSessionTextFilters runs web/session.js in node (when available) and
// checks the phone page's session parser and display filters match the
// desktop: multi-line messages stay one message, and the <context> block,
// expanded @mention file blocks with the [yy] note, harness notes, archive
// pointers and follow-up suggestions never reach a bubble.
func TestWebSessionTextFilters(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "session.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + `
const assert = require("assert");
const raw = [
  "user: <context>ctx</context>\n\n@handover.md\n\nFile \x60handover.md\x60:\n\x60\x60\x60md\n# Handover\nsecret body\n\x60\x60\x60\n\n[yy] The person sent only the handover document.",
  "assistant: 这份文档概述了项目状态。\n\n请问你希望接下来做哪一步？",
  "user: [harness] turn 1 | context 1 tokens",
  "user: summarize this\n\nFile \x60notes.txt\x60:\n\x60\x60\x60txt\nsecret notes\n\x60\x60\x60",
  "assistant: [Summary] old stuff <compaction_archives>arch</compaction_archives>",
  "assistant: reply text\n<!-- yy:follow-ups -->\n- next step",
  "user: line one\nline two"
].join("\n");
const msgs = parseSessionText(raw);
assert.strictEqual(msgs.length, 7);
assert.strictEqual(cleanUserText(msgs[0].text), "@handover.md");
assert.strictEqual(cleanAssistantText(msgs[1].text), "这份文档概述了项目状态。\n\n请问你希望接下来做哪一步？");
assert.strictEqual(cleanUserText(msgs[2].text), "");
assert.strictEqual(cleanUserText(msgs[3].text), "summarize this");
assert.strictEqual(cleanAssistantText(msgs[4].text), "");
assert.strictEqual(cleanAssistantText(msgs[5].text), "reply text");
assert.strictEqual(cleanUserText(msgs[6].text), "line one\nline two");
assert.strictEqual(cleanUserText("@handover.md\n\n[yy] just a note"), "@handover.md\n\n[yy] just a note");
assert.strictEqual(cleanUserText("read it\nFile \x60doc.md\x60:\n\x60\x60\x60md\nbefore\n\n[yy] inside\n\x60\x60\x60"), "read it");
console.log("ok");
`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("session.js checks failed: %v\n%s", err, out)
	}
}

// TestWebSessionListAndThemeHelpers runs the sidebar helpers in web/session.js
// in node: title filtering, status filters, highlight runs, day grouping
// (今天 / 昨天 / older / undated last) and the appearance preference cycle the
// web page and its settings modal rely on.
func TestWebSessionListAndThemeHelpers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "session.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + `
const assert = require("assert");
const now = new Date(2026, 11, 29, 21, 0, 0);
const list = [
  { id: "a", title: "修复登录接口 504", updated: "2026-12-29 20:01", state: "running" },
  { id: "b", title: "整理发布说明", updated: "2026-12-29 19:42", state: "idle" },
  { id: "c", title: "登录回归", updated: "2026-12-28 21:30", state: "waiting" },
  { id: "d", title: "旧会话", updated: "2026-12-20 10:00", state: "idle" },
  { id: "e", title: "没有日期", updated: "", state: "idle" }
];
assert.deepStrictEqual(filterSessions(list, "登录", "all").map(s => s.id), ["a", "c"]);
assert.deepStrictEqual(filterSessions(list, "", "running").map(s => s.id), ["a"]);
assert.deepStrictEqual(filterSessions(list, "", "waiting").map(s => s.id), ["c"]);
assert.deepStrictEqual(filterSessions(list, "  登录  ", "waiting").map(s => s.id), ["c"]);
assert.strictEqual(filterSessions(list, "", "all").length, 5);
assert.strictEqual(filterSessions(list, "不存在", "all").length, 0);
assert.deepStrictEqual(highlightParts("修复登录接口 504", "登录"), [
  { text: "修复", hit: false }, { text: "登录", hit: true }, { text: "接口 504", hit: false }
]);
assert.deepStrictEqual(highlightParts("Abc abc", "ABC"), [
  { text: "Abc", hit: true }, { text: " ", hit: false }, { text: "abc", hit: true }
]);
assert.deepStrictEqual(highlightParts("无命中", "x"), [{ text: "无命中", hit: false }]);
assert.deepStrictEqual(highlightParts("任意", ""), [{ text: "任意", hit: false }]);
assert.strictEqual(parseSessionUpdated("2026-12-29 20:01").getTime(), new Date(2026, 11, 29, 20, 1, 0).getTime());
assert.strictEqual(parseSessionUpdated("2026-12-29").getTime(), new Date(2026, 11, 29, 0, 0, 0).getTime());
assert.strictEqual(parseSessionUpdated("not a date"), null);
assert.strictEqual(parseSessionUpdated(""), null);
const groups = groupSessionsByDay(list, now);
assert.deepStrictEqual(groups.map(g => g.label), ["今天", "昨天", "12-20", "更早"]);
assert.deepStrictEqual(groups[0].items.map(s => s.id), ["a", "b"]);
assert.deepStrictEqual(groups[1].items.map(s => s.id), ["c"]);
assert.deepStrictEqual(groups[3].items.map(s => s.id), ["e"]);
assert.strictEqual(dayLabelOf("2026-12-29", now), "今天");
assert.strictEqual(dayLabelOf("2026-12-28", now), "昨天");
assert.strictEqual(dayLabelOf("", now), "更早");
assert.strictEqual(resolveTheme("system", true), "dark");
assert.strictEqual(resolveTheme("system", false), "light");
assert.strictEqual(resolveTheme("light", true), "light");
assert.strictEqual(resolveTheme("dark", false), "dark");
assert.strictEqual(nextThemePref("system"), "light");
assert.strictEqual(nextThemePref("light"), "dark");
assert.strictEqual(nextThemePref("dark"), "system");
assert.deepStrictEqual(toolSetFromList({ tools: [{ name: "yy_ask" }, { name: "yy_list_sessions" }, {}] }), { yy_ask: true, yy_list_sessions: true });
assert.deepStrictEqual(toolSetFromList(null), {});
assert.deepStrictEqual(toolSetFromList({}), {});
assert.deepStrictEqual(toolSetFromList({ tools: "bad" }), {});
assert.strictEqual(hasTool({ yy_ask: true }, "yy_ask"), true);
assert.strictEqual(hasTool({ yy_ask: true }, "yy_search_sessions"), false);
assert.strictEqual(hasTool({}, "yy_ask"), false);
assert.strictEqual(hasTool(null, "yy_ask"), false);
const oldRows = parseSessionsText("s1\tFirst chat\t2026-12-20 10:00\t3 turns\ns2\tSecond\t2026-12-20 11:00\t1 turns");
assert.deepStrictEqual(oldRows, [
  { id: "s1", title: "First chat", updated: "2026-12-20 10:00", turns: "3 turns", preview: "", failed: 0 },
  { id: "s2", title: "Second", updated: "2026-12-20 11:00", turns: "1 turns", preview: "", failed: 0 }
]);
const newRows = parseSessionsText("s1\t修复登录\t2026-12-29 20:01\t3 turns\t登录接口超时来自会话查询\t1\ns2\t空\t2026-12-29 19:00\t1 turns\t\tx");
assert.deepStrictEqual(newRows, [
  { id: "s1", title: "修复登录", updated: "2026-12-29 20:01", turns: "3 turns", preview: "登录接口超时来自会话查询", failed: 1 },
  { id: "s2", title: "空", updated: "2026-12-29 19:00", turns: "1 turns", preview: "", failed: 0 }
]);
assert.deepStrictEqual(parseSessionsText("No chats yet."), []);
assert.deepStrictEqual(parseSessionsText(""), []);
console.log("ok");
`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("session.js list/theme checks failed: %v\n%s", err, out)
	}
}

// TestWebContentSearchHelpers runs the yy_search_sessions helpers in
// web/session.js in node: the JSON answer is parsed with the same drops as
// the phone client, snippets are split by rune spans (multi-byte text and
// overlapping spans included), and hits flatten into one card per match.
func TestWebContentSearchHelpers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "session.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + `
const assert = require("assert");
assert.deepStrictEqual(parseSearchResult(""), { sessions: [], total: 0, skipped: 0, truncated: false });
assert.deepStrictEqual(parseSearchResult("not json"), { sessions: [], total: 0, skipped: 0, truncated: false });
const res = parseSearchResult(JSON.stringify({
  sessions: [
    { id: "s1", title: "Alpha", hits: [
      { turn: 2, reply: true, archived: true, snippet: "find needle", spans: [{ start: 5, end: 11 }, { start: -1, end: 2 }, { start: 3, end: 3 }] },
      { snippet: "" }
    ] },
    { id: "s2", title: "Empty", hits: [] },
    { id: "", title: "NoID", hits: [{ snippet: "x" }] }
  ],
  total: 7, skipped: 1, truncated: true
}));
assert.strictEqual(res.total, 7);
assert.strictEqual(res.skipped, 1);
assert.strictEqual(res.truncated, true);
assert.strictEqual(res.sessions.length, 1);
assert.strictEqual(res.sessions[0].id, "s1");
assert.strictEqual(res.sessions[0].title, "Alpha");
assert.strictEqual(res.sessions[0].hits.length, 1);
assert.deepStrictEqual(res.sessions[0].hits[0], {
  turn: 2, reply: true, artifact: false, archived: true, snippet: "find needle", spans: [{ start: 5, end: 11 }]
});
const fb = parseSearchResult(JSON.stringify({ sessions: [{ id: "s1", hits: [{ snippet: "a" }, { snippet: "b" }] }] }));
assert.strictEqual(fb.total, 2);
const items = contentHitItems(res);
assert.strictEqual(items.total, 7);
assert.strictEqual(items.items.length, 1);
assert.strictEqual(items.items[0].sid, "s1");
assert.strictEqual(items.items[0].title, "Alpha");
assert.strictEqual(contentHitItems(fb).total, 2);
assert.deepStrictEqual(contentHitItems(null), { total: 0, items: [] });
assert.deepStrictEqual(searchSpansParts("find needle", [{ start: 5, end: 11 }]), [
  { text: "find ", hit: false }, { text: "needle", hit: true }
]);
assert.deepStrictEqual(searchSpansParts("修复登录接口 504", [{ start: 2, end: 4 }]), [
  { text: "修复", hit: false }, { text: "登录", hit: true }, { text: "接口 504", hit: false }
]);
// Rune spans count code points, not UTF-16 units: an emoji is one rune.
assert.deepStrictEqual(searchSpansParts("\u{1F680} needle", [{ start: 2, end: 8 }]), [
  { text: "\u{1F680} ", hit: false }, { text: "needle", hit: true }
]);
// Overlapping and unsorted spans merge; out-of-range spans clamp.
assert.deepStrictEqual(searchSpansParts("abcdef", [{ start: 3, end: 9 }, { start: 1, end: 3 }, { start: 0, end: 0 }]), [
  { text: "a", hit: false }, { text: "bcdef", hit: true }
]);
assert.deepStrictEqual(searchSpansParts("abc", []), [{ text: "abc", hit: false }]);
console.log("ok");
`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("session.js search checks failed: %v\n%s", err, out)
	}
}

// TestWebUsageAndWorkspaceHelpers runs the usage and read-only workspace
// helpers in web/session.js in node: thousand separators, yy_usage parsing
// (unknown cost is never shown as zero), the usage summary lines and notes,
// and the yy_ws_tree/yy_ws_git parsers that drop unsafe paths.
func TestWebUsageAndWorkspaceHelpers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "session.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + `
const assert = require("assert");
assert.strictEqual(formatCount(0), "0");
assert.strictEqual(formatCount(999), "999");
assert.strictEqual(formatCount(1000), "1,000");
assert.strictEqual(formatCount(1234567), "1,234,567");
assert.strictEqual(formatCount(-5), "0");

const zero = { sessions: 0, turns: 0, inputTokens: 0, outputTokens: 0, cachedTokens: 0, reasoningTokens: 0,
  costMicros: 0, costKnown: false, elapsedMs: 0, truncated: false };
assert.deepStrictEqual(parseUsageResult(""), zero);
assert.deepStrictEqual(parseUsageResult("not json"), zero);
const u = parseUsageResult(JSON.stringify({
  sessions: 3, turns: 7, input_tokens: 1234, output_tokens: 56, cached_tokens: 10, reasoning_tokens: 5,
  cost_micros: 500000, cost_known: false, elapsed_ms: 65000, truncated: true
}));
assert.strictEqual(u.sessions, 3);
assert.strictEqual(u.inputTokens, 1234);
assert.strictEqual(u.costKnown, false);
assert.strictEqual(u.truncated, true);
const neg = parseUsageResult(JSON.stringify({ sessions: -1, input_tokens: -9, cost_known: true }));
assert.strictEqual(neg.sessions, 0);
assert.strictEqual(neg.inputTokens, 0);
assert.strictEqual(neg.costKnown, true);

assert.strictEqual(usageHasData(zero), false);
assert.strictEqual(usageHasData(null), false);
assert.strictEqual(usageHasData(u), true);
assert.strictEqual(usageHasData({ sessions: 0, inputTokens: 1 }), true);

assert.strictEqual(formatUsageCost(0), "$0.00");
assert.strictEqual(formatUsageCost(5000), "$0.0050");
assert.strictEqual(formatUsageCost(1250000), "$1.25");
assert.strictEqual(formatUsageElapsed(12000), "12s");
assert.strictEqual(formatUsageElapsed(65000), "1m 05s");
assert.strictEqual(formatUsageElapsed(3900000), "1h 05m");

assert.strictEqual(usageCostText(u), "$0.50 + 部分未知");
assert.strictEqual(usageCostText({ costKnown: false, costMicros: 0 }), "费用未知");
assert.strictEqual(usageCostText({ costKnown: true, costMicros: 1250000 }), "$1.25");

const lines = usageLines(u);
const lineMap = {};
lines.forEach(function (l) { lineMap[l.label] = l.value; });
assert.strictEqual(lineMap["总 Token"], "1,290");
assert.strictEqual(lineMap["输入 / 输出"], "1,234 / 56");
assert.strictEqual(lineMap["缓存 / 推理"], "10 / 5");
assert.strictEqual(lineMap["费用"], "$0.50 + 部分未知");
assert.strictEqual(lineMap["会话 / 回合"], "3 个会话 · 7 轮");
assert.strictEqual(lineMap["耗时"], "1m 05s");
assert.deepStrictEqual(usageLines(zero), []);

const notes = usageNotes(u);
assert.strictEqual(notes.length, 2);
assert.ok(notes[0].indexOf("部分模型未配置价格") >= 0);
assert.ok(notes[1].indexOf("仅统计最近 90 天") >= 0);
assert.deepStrictEqual(usageNotes({ sessions: 1, costKnown: true, truncated: false }), []);

assert.deepStrictEqual(parseWsTree(""), { path: "", entries: [], depth: 0, truncated: false });
assert.deepStrictEqual(parseWsTree("bad"), { path: "", entries: [], depth: 0, truncated: false });
const tree = parseWsTree(JSON.stringify({
  path: "", depth: 1, truncated: true,
  entries: [
    { path: "src", dir: true }, { path: "README.md" },
    { path: "../outside" }, { path: "/abs" }, { path: "a/../b" }, { path: "a\\\\b" }, { path: "C:/x" }, { path: "" }
  ]
}));
assert.strictEqual(tree.depth, 1);
assert.strictEqual(tree.truncated, true);
assert.deepStrictEqual(tree.entries, [{ path: "src", dir: true }, { path: "README.md", dir: false }]);
assert.strictEqual(safeRelPath("src/a.go"), true);
assert.strictEqual(safeRelPath("src"), true);
assert.strictEqual(safeRelPath("../x"), false);
assert.strictEqual(safeRelPath("/a"), false);
assert.strictEqual(safeRelPath("a//b"), false);
assert.strictEqual(safeRelPath("C:/a"), false);
assert.strictEqual(safeRelPath(""), false);

assert.strictEqual(parseWsGit("").isRepo, false);
assert.strictEqual(parseWsGit("bad").isRepo, false);
const g = parseWsGit(JSON.stringify({
  is_repo: true, branch: "main", dirty: 2, ahead: 1, behind: 3,
  commit: "abc123", subject: "fix: thing", at: "2026-12-29T10:00:00+08:00",
  detached: false, upstream: true
}));
assert.strictEqual(g.isRepo, true);
assert.strictEqual(g.branch, "main");
assert.strictEqual(g.dirty, 2);
assert.strictEqual(g.behind, 3);
assert.strictEqual(parseWsGit(JSON.stringify({ is_repo: true, dirty: -4 })).dirty, 0);

assert.deepStrictEqual(wsGitLines(parseWsGit("")), []);
const gl = wsGitLines(g);
const glMap = {};
gl.forEach(function (l) { glMap[l.label] = l.value; });
assert.strictEqual(glMap["分支"], "main");
assert.strictEqual(glMap["状态"], "2 个未提交改动");
assert.strictEqual(glMap["同步"], "领先 1 · 落后 3");
assert.strictEqual(glMap["最近提交"], "abc123 · fix: thing · 2026-12-29");
const det = {};
wsGitLines({ isRepo: true, detached: true, dirty: 0, branch: "" }).forEach(function (l) { det[l.label] = l.value; });
assert.strictEqual(det["分支"], "分离 HEAD");
assert.strictEqual(det["状态"], "工作区干净");
assert.strictEqual(det["同步"], undefined);
console.log("ok");
`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("session.js usage/workspace checks failed: %v\n%s", err, out)
	}
}
