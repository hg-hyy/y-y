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
