package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// countExact counts the texts of the window that are exactly s, so a test
// can tell a badge from a filter chip that shares its words.
func countExact(tt *ui.Tester, s string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == s {
			n++
		}
	}
	return n
}

func TestSplitHighlight(t *testing.T) {
	for _, tc := range []struct {
		title, query string
		want         []titlePart
	}{
		{"Today chat", "", []titlePart{{Text: "Today chat"}}},
		{"Today chat", "   ", []titlePart{{Text: "Today chat"}}},
		{"Today chat", "today", []titlePart{{Text: "Today", Hit: true}, {Text: " chat"}}},
		{"Today chat", "CHAT", []titlePart{{Text: "Today "}, {Text: "chat", Hit: true}}},
		{"今天聊天记录", "聊天", []titlePart{{Text: "今天"}, {Text: "聊天", Hit: true}, {Text: "记录"}}},
		{"abcabc", "bc", []titlePart{{Text: "a"}, {Text: "bc", Hit: true}, {Text: "a"}, {Text: "bc", Hit: true}}},
		{"abc", "zzz", []titlePart{{Text: "abc"}}},
		{"abc", "abc", []titlePart{{Text: "abc", Hit: true}}},
	} {
		got := splitHighlight(tc.title, tc.query)
		if len(got) != len(tc.want) {
			t.Fatalf("splitHighlight(%q, %q) = %+v, want %+v", tc.title, tc.query, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("splitHighlight(%q, %q)[%d] = %+v, want %+v", tc.title, tc.query, i, got[i], tc.want[i])
			}
		}
	}
}

func TestSpanHighlight(t *testing.T) {
	sp := func(a, b int) remoteclient.SearchSpan { return remoteclient.SearchSpan{Start: a, End: b} }
	for _, tc := range []struct {
		name  string
		text  string
		spans []remoteclient.SearchSpan
		want  []titlePart
	}{
		{"empty", "", nil, []titlePart{{Text: ""}}},
		{"plain", "no match", nil, []titlePart{{Text: "no match"}}},
		{"single", "find needle", []remoteclient.SearchSpan{sp(5, 11)}, []titlePart{
			{Text: "find "}, {Text: "needle", Hit: true},
		}},
		{"chinese", "修复登录接口", []remoteclient.SearchSpan{sp(2, 4)}, []titlePart{
			{Text: "修复"}, {Text: "登录", Hit: true}, {Text: "接口"},
		}},
		{"overlap-merge", "abcdef", []remoteclient.SearchSpan{sp(3, 9), sp(1, 3), sp(0, 0)}, []titlePart{
			{Text: "a"}, {Text: "bcdef", Hit: true},
		}},
		{"clamp", "abc", []remoteclient.SearchSpan{sp(-2, 2)}, []titlePart{
			{Text: "ab", Hit: true}, {Text: "c"},
		}},
	} {
		got := spanHighlight(tc.text, tc.spans)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: spanHighlight = %+v, want %+v", tc.name, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: spanHighlight[%d] = %+v, want %+v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestTurnsLabelAndSessionMeta(t *testing.T) {
	for in, want := range map[string]string{
		"":        "",
		"   ":     "",
		"1 turns": "1 个回合",
		"3 turns": "3 个回合",
		"12":      "12 个回合",
	} {
		if got := turnsLabel(in); got != want {
			t.Fatalf("turnsLabel(%q) = %q, want %q", in, got, want)
		}
	}
	if got, want := turnsLabel("many turns"), remoteclient.FormatTurns("many turns"); got != want {
		t.Fatalf("turnsLabel fallback = %q, want %q", got, want)
	}

	if got, want := sessionMeta(remoteclient.Session{Updated: "2026-12-29 22:11", Turns: "2 turns"}),
		"2026-12-29 22:11 · 2 个回合"; got != want {
		t.Fatalf("sessionMeta = %q, want %q", got, want)
	}
	if got, want := sessionMeta(remoteclient.Session{Updated: "2026-12-29 22:11"}), "2026-12-29 22:11"; got != want {
		t.Fatalf("sessionMeta without turns = %q, want %q", got, want)
	}
	if got := sessionMeta(remoteclient.Session{Turns: "2 turns"}); got != "2 个回合" {
		t.Fatalf("sessionMeta without time = %q", got)
	}
	if got := sessionMeta(remoteclient.Session{}); got != "" {
		t.Fatalf("sessionMeta empty = %q", got)
	}
}

func TestRemoteToolWhitelistPinned(t *testing.T) {
	want := []string{
		"yy_ask", "yy_turn", "yy_approve", "yy_answer", "yy_cancel", "yy_screen",
		"yy_llm_list", "yy_llm_pick", "yy_list_sessions", "yy_read_session",
		"yy_search_sessions", "yy_usage", "yy_ws_tree", "yy_ws_git",
		"yy_read_file", "yy_search", "yy_now",
		"yy_write_file", "yy_edit_file", "yy_bash",
	}
	if len(remoteToolWhitelist) != len(want) {
		t.Fatalf("remoteToolWhitelist = %v, want %v", remoteToolWhitelist, want)
	}
	for i, name := range want {
		if remoteToolWhitelist[i] != name {
			t.Fatalf("remoteToolWhitelist[%d] = %q, want %q", i, remoteToolWhitelist[i], name)
		}
	}
	// The table must equal the desktop's single source, so adding a remote
	// tool on one side only fails here.
	scopes := remote.ToolScopes()
	if len(scopes) != len(want) {
		t.Fatalf("remote.ToolScopes() has %d tools, phone whitelist has %d", len(scopes), len(want))
	}
	for _, name := range want {
		if _, ok := scopes[name]; !ok {
			t.Fatalf("remote.ToolScopes() lacks phone-whitelisted tool %q", name)
		}
	}
}

// TestCapabilitiesDegradeToHidden pins the capability helper: entries newer
// than the desktop stay hidden while the tool list is empty (check failed or
// old desktop) and appear only when the desktop lists the tool.
func TestCapabilitiesDegradeToHidden(t *testing.T) {
	a := newApp()
	if a.hasTool("yy_search_sessions") {
		t.Fatal("hasTool is true before any capability list arrived")
	}
	a.caps.Set(nil)
	if a.hasTool("yy_ask") {
		t.Fatal("hasTool is true after a failed capability check")
	}
	a.caps.Set([]string{"yy_ask", "yy_list_sessions"})
	if !a.hasTool("yy_ask") || !a.hasTool("yy_list_sessions") {
		t.Fatal("hasTool misses a tool the desktop listed")
	}
	if a.hasTool("yy_search_sessions") {
		t.Fatal("hasTool reports a tool the desktop did not list")
	}
}

func TestSessionCountsFollowCurrentChat(t *testing.T) {
	a := newApp()
	a.sessions.Set([]remoteclient.Session{{ID: "s1", Title: "A"}, {ID: "s2", Title: "B"}})
	a.sessionID.Set("s1")
	if all, running, waiting := a.sessionCounts(); all != 2 || running != 0 || waiting != 0 {
		t.Fatalf("idle counts = %d/%d/%d, want 2/0/0", all, running, waiting)
	}
	a.turnBusy.Set(true)
	if all, running, waiting := a.sessionCounts(); all != 2 || running != 1 || waiting != 0 {
		t.Fatalf("busy counts = %d/%d/%d, want 2/1/0", all, running, waiting)
	}
	a.ap.Set(&approvalView{ID: "ap_1", Tool: "yy_bash", Summary: "echo hi"})
	if all, running, waiting := a.sessionCounts(); all != 2 || running != 0 || waiting != 1 {
		t.Fatalf("waiting counts = %d/%d/%d, want 2/0/1", all, running, waiting)
	}
	a.ap.Set(nil)
	a.turnBusy.Set(false)
	// The live state only marks the chat on screen; another row stays plain.
	a.sessionID.Set("s2")
	a.turnBusy.Set(true)
	if st := a.sessionStatus(remoteclient.Session{ID: "s1"}); st != "" {
		t.Fatalf("another chat got status %q, want none", st)
	}
	if st := a.sessionStatus(remoteclient.Session{ID: "s2"}); st != "run" {
		t.Fatalf("the chat on screen status = %q, want run", st)
	}
}

func TestProtoSessionList(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	now := time.Now()
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "First chat", Updated: now.Format("2006-01-02 15:04"), Turns: "3 turns"},
		{ID: "s2", Title: "Old chat", Updated: now.AddDate(0, 0, -1).Format("2006-01-02 15:04"), Turns: "1 turns"},
	})
	a.sessionID.Set("s1")
	a.turnBusy.Set(true)
	a.deviceLine.Set("我的手机 · d1")
	tt := newTestWindow(t, a)
	tt.Frame()

	for _, want := range []string{
		"会话", "打开设置", "搜索会话", "新对话",
		"全部", "运行中", "待处理", "今天", "昨天",
		"First chat", "Old chat", "3 个回合", "1 个回合",
		"我的手机", "已连接 · 远程工作区", "设备设置",
		"刷新", "修改地址/重新配对", "移除本设备",
	} {
		if !tt.HasText(want) {
			t.Fatalf("session list lacks %q: %q", want, tt.Texts())
		}
	}
	if n := countExact(tt, "运行中"); n != 2 {
		t.Fatalf("运行中 appears %d times, want the filter chip and the running badge: %q", n, tt.Texts())
	}
	if n := countExact(tt, "待批准"); n != 0 {
		t.Fatalf("待批准 badge shows while only running: %q", tt.Texts())
	}
	if all, running, waiting := a.sessionCounts(); all != 2 || running != 1 || waiting != 0 {
		t.Fatalf("counts = %d/%d/%d, want 2/1/0", all, running, waiting)
	}

	// The running filter keeps the current chat and hides the rest.
	if err := tt.Click("筛选运行中"); err != nil {
		t.Fatalf("click 筛选运行中: %v", err)
	}
	tt.Frame()
	if a.filter.Peek() != "running" {
		t.Fatalf("filter = %q, want running", a.filter.Peek())
	}
	if !tt.HasText("First chat") || tt.HasText("Old chat") {
		t.Fatalf("running filter kept the wrong chats: %q", tt.Texts())
	}

	// Waiting for approval replaces the running badge and moves the chat to
	// the waiting filter; the running filter is now empty.
	a.turnBusy.Set(false)
	a.ap.Set(&approvalView{ID: "ap_1", Tool: "yy_bash", Summary: "echo hi"})
	tt.Frame()
	if !tt.HasText("没有符合条件的会话。") {
		t.Fatalf("empty running filter lacks its note: %q", tt.Texts())
	}
	if err := tt.Click("筛选待处理"); err != nil {
		t.Fatalf("click 筛选待处理: %v", err)
	}
	tt.Frame()
	if !tt.HasText("First chat") || tt.HasText("Old chat") {
		t.Fatalf("waiting filter kept the wrong chats: %q", tt.Texts())
	}
	if n := countExact(tt, "待批准"); n != 1 {
		t.Fatalf("待批准 badge count = %d, want 1: %q", n, tt.Texts())
	}
	if err := tt.Click("筛选全部"); err != nil {
		t.Fatalf("click 筛选全部: %v", err)
	}
	tt.Frame()
	if !tt.HasText("First chat") || !tt.HasText("Old chat") {
		t.Fatalf("all filter hid a chat: %q", tt.Texts())
	}

	// The top gear and the device card gear both open settings; 完成 closes it.
	if err := tt.Click("打开设置"); err != nil {
		t.Fatalf("click 打开设置: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Peek() {
		t.Fatal("打开设置 did not open the settings dialog")
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("click 完成: %v", err)
	}
	tt.Frame()
	if a.settingsOpen.Peek() {
		t.Fatal("完成 did not close the settings dialog")
	}
	if err := tt.Click("设备设置"); err != nil {
		t.Fatalf("click 设备设置: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Peek() {
		t.Fatal("设备设置 did not open the settings dialog")
	}
}

// TestProtoSessionPreviewAndFailedBadge checks the chat card shows the
// one-line preview and the danger failed badge, that a running chat keeps its
// running badge instead of the failed one, and that a 4-column old desktop
// (no preview, zero failures) renders neither.
func TestProtoSessionPreviewAndFailedBadge(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	now := time.Now()
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "修复登录", Updated: now.Format("2006-01-02 15:04"), Turns: "3 turns", Preview: "登录接口的超时来自会话查询", Failed: 1},
		{ID: "s2", Title: "旧服务端", Updated: now.AddDate(0, 0, -1).Format("2006-01-02 15:04"), Turns: "1 turns"},
	})
	a.sessionID.Set("s1")
	a.turnBusy.Set(true)
	tt := newTestWindow(t, a)
	tt.Frame()
	if !tt.HasText("登录接口的超时来自会话查询") {
		t.Fatalf("preview missing from the chat card: %q", tt.Texts())
	}
	if n := countExact(tt, "1 失败"); n != 0 {
		t.Fatalf("failed badge shows while the chat is running: %q", tt.Texts())
	}
	if n := countExact(tt, "运行中"); n != 2 {
		t.Fatalf("运行中 count = %d, want the chip and the running badge: %q", n, tt.Texts())
	}
	a.turnBusy.Set(false)
	tt.Frame()
	if n := countExact(tt, "1 失败"); n != 1 {
		t.Fatalf("failed badge count = %d, want 1: %q", n, tt.Texts())
	}
	// The old desktop row has neither preview nor failed badge.
	a.sessions.Set([]remoteclient.Session{
		{ID: "s2", Title: "旧服务端", Updated: now.Format("2006-01-02 15:04"), Turns: "1 turns"},
	})
	a.sessionID.Set("s2")
	tt.Frame()
	if tt.HasText("1 失败") || tt.HasText("0 失败") {
		t.Fatalf("old 4-column row shows a failed badge: %q", tt.Texts())
	}
}

func TestProtoSessionSearch(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	now := time.Now()
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "Today chat", Updated: now.Format("2006-01-02 15:04"), Turns: "2 turns"},
		{ID: "s2", Title: "Yesterday chat", Updated: now.AddDate(0, 0, -1).Format("2006-01-02 15:04"), Turns: "1 turns"},
	})
	a.query.Set("chat")
	tt := newTestWindow(t, a)
	tt.Frame()

	for _, want := range []string{"匹配 2 个会话", "标题", "清除搜索", "Today ", "chat", "Yesterday "} {
		if !tt.HasText(want) {
			t.Fatalf("search view lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("今天") || tt.HasText("昨天") {
		t.Fatalf("a search should list matches flat, without day headings: %q", tt.Texts())
	}
	if tt.HasText("Today chat") {
		t.Fatalf("a highlighted title should be split into segments: %q", tt.Texts())
	}

	// A query with no match says so; the clear button brings the grouped list
	// back.
	a.query.Set("zzz")
	tt.Frame()
	if !tt.HasText("没有匹配的会话") {
		t.Fatalf("no-match view lacks its note: %q", tt.Texts())
	}
	if err := tt.Click("清除搜索"); err != nil {
		t.Fatalf("click 清除搜索: %v", err)
	}
	tt.Frame()
	if a.query.Peek() != "" {
		t.Fatalf("query after clear = %q", a.query.Peek())
	}
	if tt.HasText("清除搜索") || tt.HasText("匹配 2 个会话") {
		t.Fatalf("search chrome stayed after clearing: %q", tt.Texts())
	}
	if !tt.HasText("今天") || !tt.HasText("昨天") || !tt.HasText("Today chat") {
		t.Fatalf("clearing the search did not restore the grouped list: %q", tt.Texts())
	}
}

func TestProtoSessionContentSearch(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	now := time.Now()
	updated := now.Format("2006-01-02 15:04")
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "Alpha", Updated: updated, Turns: "2 turns"},
		{ID: "s2", Title: "Beta", Updated: updated, Turns: "1 turns"},
	})
	a.query.Set("needle")
	a.caps.Set([]string{"yy_ask", "yy_list_sessions", "yy_search_sessions"})
	tt := newTestWindow(t, a)
	tt.Frame()
	// Mounting the list re-schedules the search; with no client the hits
	// stay empty, so the content group is hidden.
	if tt.HasText("消息内容命中") || tt.HasText("全文检索") {
		t.Fatalf("content group shown without hits: %q", tt.Texts())
	}
	if !tt.HasText("没有匹配的会话") {
		t.Fatalf("no-match view lacks its note: %q", tt.Texts())
	}

	// With hits the group shows its count and the snippet's highlighted
	// segments, and the title group stays hidden when no title matched.
	a.searchHits.Set(&remoteclient.SearchResult{
		Total: 3,
		Sessions: []remoteclient.SearchSession{{
			ID: "s1", Title: "Alpha",
			Hits: []remoteclient.SearchHit{{
				Turn: 2, Snippet: "find needle here", Spans: []remoteclient.SearchSpan{{Start: 5, End: 11}},
			}},
		}},
	})
	tt.Frame()
	for _, want := range []string{"消息内容命中 3 处", "全文检索", "find ", "needle", " here", "Alpha · " + updated} {
		if !tt.HasText(want) {
			t.Fatalf("content search view lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("匹配 0 个会话") || tt.HasText("标题") || tt.HasText("没有匹配的会话") {
		t.Fatalf("content-only match showed the title group or empty note: %q", tt.Texts())
	}

	// A title match adds the title group above the content group.
	a.query.Set("Alph")
	a.searchHits.Set(&remoteclient.SearchResult{
		Total: 1,
		Sessions: []remoteclient.SearchSession{{
			ID: "s1", Title: "Alpha",
			Hits: []remoteclient.SearchHit{{Snippet: "Alph in body", Spans: []remoteclient.SearchSpan{{Start: 0, End: 4}}}},
		}},
	})
	tt.Frame()
	for _, want := range []string{"匹配 1 个会话", "标题", "消息内容命中 1 处", "全文检索"} {
		if !tt.HasText(want) {
			t.Fatalf("both groups lack %q: %q", want, tt.Texts())
		}
	}
	// Without the capability the content group stays hidden.
	a.caps.Set([]string{"yy_ask", "yy_list_sessions"})
	tt.Frame()
	if tt.HasText("消息内容命中") || tt.HasText("全文检索") {
		t.Fatalf("content group shown without yy_search_sessions: %q", tt.Texts())
	}
	if !tt.HasText("匹配 1 个会话") {
		t.Fatalf("title group disappeared without the capability: %q", tt.Texts())
	}
	// Clearing the query drops the content group and restores the day list.
	if err := tt.Click("清除搜索"); err != nil {
		t.Fatalf("click 清除搜索: %v", err)
	}
	tt.Frame()
	if a.query.Peek() != "" {
		t.Fatalf("query after clear = %q", a.query.Peek())
	}
	if tt.HasText("消息内容命中") || tt.HasText("全文检索") || tt.HasText("匹配 1 个会话") {
		t.Fatalf("search chrome stayed after clearing: %q", tt.Texts())
	}
	if !tt.HasText("今天") {
		t.Fatalf("clearing the search did not restore the day list: %q", tt.Texts())
	}
}

func TestProtoChatDockModelPill(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.modelName.Set("Fast")
	tt := newTestWindow(t, a)
	tt.Frame()

	for _, want := range []string{"返回会话", "看桌面", "桌面", "模型：Fast", "发送", "空闲", "请在桌面端添加附件"} {
		if !tt.HasText(want) {
			t.Fatalf("chat view lacks %q: %q", want, tt.Texts())
		}
	}
	// B5b option B: attachments are desktop-only, so the dock shows a plain
	// note instead of a plus button that could not do anything.
	if tt.HasExactText("+") || tt.HasExactText("添加附件") {
		t.Fatalf("chat dock still offers an attachment button: %q", tt.Texts())
	}
	title, ok := tt.Find("My chat")
	if !ok {
		t.Fatal("no chat title box")
	}
	pill, ok := tt.Find("模型：Fast")
	if !ok {
		t.Fatal("no model pill box")
	}
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatal("no send button box")
	}
	if pill.Center().Y <= title.Center().Y+title.H {
		t.Fatalf("model pill (y=%.1f) should sit in the dock below the title bar (title y=%.1f h=%.1f)",
			pill.Center().Y, title.Y, title.H)
	}
	if pill.X+pill.W > send.X+0.5 {
		t.Fatalf("model pill right edge %.1f should be left of send left edge %.1f", pill.X+pill.W, send.X)
	}
	if d := pill.Center().Y - send.Center().Y; d < -4 || d > 4 {
		t.Fatalf("model pill and send are not on the same row: dy=%.1f", d)
	}

	// Without a model the pill falls back to 模型.
	a.modelName.Set("")
	tt.Frame()
	if !tt.HasExactText("模型") {
		t.Fatalf("pill without a model lacks the 模型 fallback: %q", tt.Texts())
	}
}

func TestProtoModelSheet(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.modelName.Set("Fast")
	a.modelCur.Set("m1")
	a.models.Set([]remoteclient.ModelInfo{
		{ID: "m1", Name: "Fast", Model: "fast-1", Active: true},
		{ID: "m2", Name: "Smart", Model: "smart-1"},
	})
	a.modelOpen.Set(true)
	tt := newTestWindow(t, a)
	tt.Frame()

	for _, want := range []string{
		"选择模型",
		"仅影响当前会话 · 从下一回合生效",
		"Fast", "Smart", "fast-1", "smart-1", "当前",
		"其他模型…（在桌面端 设置 › 模型 添加）",
		"运行中切换会排到下一回合，不打断当前回合与已发出的审批；模型列表来自桌面端已配置的条目，密钥不会下发到手机。",
		"关闭",
	} {
		if !tt.HasText(want) {
			t.Fatalf("model sheet lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	tt.Frame()
	if a.modelOpen.Peek() {
		t.Fatal("关闭 did not close the model sheet")
	}
}

func TestProtoSettingsTabs(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	a.deviceLine.Set("我的手机 · d1")
	a.fpLabel.Set("AA:BB")
	a.openSettings()
	tt := newTestWindow(t, a)
	tt.Frame()

	for _, want := range []string{
		"设置", "完成", "通用", "模型", "安全", "用量",
		"外观", "跟随系统", "浅色", "深色",
		"当前设备", "设备：我的手机 · d1", "证书指纹：AA:BB",
		"工作区", "远程工作区 · 只读",
		"手机端只读展示桌面端的远程工作区；切换工作区、工作树与文件改动请在桌面端操作。",
		"修改地址/重新配对", "移除本设备",
	} {
		if !tt.HasText(want) {
			t.Fatalf("general tab lacks %q: %q", want, tt.Texts())
		}
	}

	// Appearance applies at once and is saved for the next run.
	if err := tt.Click("外观 深色"); err != nil {
		t.Fatalf("click 外观 深色: %v", err)
	}
	tt.Frame()
	if a.theme.Peek() != "dark" || a.save.Theme != "dark" || themeSource(a.theme.Peek()) != mygo.ThemeDark {
		t.Fatalf("dark choice: theme=%q saved=%q", a.theme.Peek(), a.save.Theme)
	}
	b := newApp()
	b.loadState()
	if b.theme.Peek() != "dark" || themeSource(b.theme.Peek()) != mygo.ThemeDark {
		t.Fatalf("reloaded theme = %q, want dark", b.theme.Peek())
	}
	if err := tt.Click("外观 浅色"); err != nil {
		t.Fatalf("click 外观 浅色: %v", err)
	}
	tt.Frame()
	if a.theme.Peek() != "light" || a.save.Theme != "light" {
		t.Fatalf("light choice: theme=%q saved=%q", a.theme.Peek(), a.save.Theme)
	}
	if err := tt.Click("外观 跟随系统"); err != nil {
		t.Fatalf("click 外观 跟随系统: %v", err)
	}
	tt.Frame()
	if a.theme.Peek() != "system" || a.save.Theme != "" || themeSource(a.theme.Peek()) != mygo.ThemeSystem {
		t.Fatalf("system choice: theme=%q saved=%q", a.theme.Peek(), a.save.Theme)
	}

	// Model tab: read-only list of the desktop's models and how to switch.
	a.modelName.Set("Fast")
	a.modelCur.Set("m1")
	a.models.Set([]remoteclient.ModelInfo{
		{ID: "m1", Name: "Fast", Model: "fast-1", Active: true},
		{ID: "m2", Name: "Smart", Model: "smart-1"},
	})
	if err := tt.Click("页签模型"); err != nil {
		t.Fatalf("click 页签模型: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"当前会话的模型", "当前模型：Fast", "Fast", "Smart", "fast-1", "当前",
		"仅影响当前会话 · 从下一回合生效；切换请在对话页发送键左侧的模型按钮中选择。",
		"端点与密钥只在桌面端，不会下发到手机。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("model tab lacks %q: %q", want, tt.Texts())
		}
	}
	a.models.Set(nil)
	tt.Frame()
	if !tt.HasText("桌面端没有配置可选模型。") {
		t.Fatalf("empty model tab lacks its note: %q", tt.Texts())
	}

	// Security tab: red lines and the fixed tool whitelist, all read-only.
	if err := tt.Click("页签安全"); err != nil {
		t.Fatalf("click 页签安全: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"审批", "审批模式由桌面端决定，手机端不能修改。", "远程审批没有「记住允许」",
		"写入与桌面控制", "受桌面端审批、红线与 OS 沙箱约束；手机端只发起请求。",
		"远程工具白名单", "端点与密钥只在桌面端。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("security tab lacks %q: %q", want, tt.Texts())
		}
	}
	for _, name := range remoteToolWhitelist {
		if !tt.HasExactText(name) {
			t.Fatalf("security tab lacks whitelisted tool %q: %q", name, tt.Texts())
		}
	}
	for _, banned := range []string{"允许一次", "记住允许", "审批模式：", "工作树"} {
		if tt.HasExactText(banned) {
			t.Fatalf("security tab shows a control it must not: %q", banned)
		}
	}

	// Usage tab: no estimated numbers.
	if err := tt.Click("页签用量"); err != nil {
		t.Fatalf("click 页签用量: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"用量统计", "远程用量统计尚未接入，手机端不显示估算数字。", "真实用量请回桌面端查看。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("usage tab lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("click 完成: %v", err)
	}
	tt.Frame()
	if a.settingsOpen.Peek() {
		t.Fatal("完成 did not close the settings dialog")
	}
	if tt.HasText("页签通用") {
		t.Fatalf("the closed settings dialog is still drawn: %q", tt.Texts())
	}
}

func TestCloseOverlaysClosesSettings(t *testing.T) {
	a := newApp()
	a.settingsOpen.Set(true)
	a.modelOpen.Set(true)
	a.rmOpen.Set(true)
	a.errOpen.Set(true)
	a.closeOverlays()
	if a.settingsOpen.Peek() || a.modelOpen.Peek() || a.rmOpen.Peek() || a.errOpen.Peek() {
		t.Fatalf("closeOverlays left an overlay open: settings=%v model=%v rm=%v err=%v",
			a.settingsOpen.Peek(), a.modelOpen.Peek(), a.rmOpen.Peek(), a.errOpen.Peek())
	}
}

// TestUsageFormatHelpers pins the number, cost and elapsed formatting of the
// phone's usage pane: thousand separators, the desktop's cost rules and the
// unpriced-model wording that never turns an unknown cost into zero.
func TestUsageFormatHelpers(t *testing.T) {
	for in, want := range map[int64]string{
		0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -5: "0",
	} {
		if got := formatCount(in); got != want {
			t.Fatalf("formatCount(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int64]string{
		0: "$0.00", 5000: "$0.0050", 1250000: "$1.25",
	} {
		if got := formatUsageCost(in); got != want {
			t.Fatalf("formatUsageCost(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int64]string{
		12000: "12s", 65000: "1m 05s", 3900000: "1h 05m",
	} {
		if got := formatUsageElapsed(in); got != want {
			t.Fatalf("formatUsageElapsed(%d) = %q, want %q", in, got, want)
		}
	}
	u := &remoteclient.UsageResult{Sessions: 3, Turns: 7, InputTokens: 1234, OutputTokens: 56, CachedTokens: 10,
		ReasoningTokens: 5, CostMicros: 500000, CostKnown: false, ElapsedMS: 65000, Truncated: true}
	if got := usageCostText(u); got != "$0.50 + 部分未知" {
		t.Fatalf("usageCostText mixed = %q", got)
	}
	if got := usageCostText(&remoteclient.UsageResult{CostKnown: true, CostMicros: 1250000}); got != "$1.25" {
		t.Fatalf("usageCostText known = %q", got)
	}
	if got := usageCostText(&remoteclient.UsageResult{}); got != "费用未知" {
		t.Fatalf("usageCostText unknown = %q", got)
	}
	rows := map[string]string{}
	for _, r := range usageRows(u) {
		rows[r[0]] = r[1]
	}
	for label, want := range map[string]string{
		"总 Token": "1,290", "输入 / 输出": "1,234 / 56", "缓存 / 推理": "10 / 5",
		"费用": "$0.50 + 部分未知", "会话 / 回合": "3 个会话 · 7 轮", "耗时": "1m 05s",
	} {
		if rows[label] != want {
			t.Fatalf("usageRows[%q] = %q, want %q", label, rows[label], want)
		}
	}
	if got := usageRows(&remoteclient.UsageResult{}); len(got) != 0 {
		t.Fatalf("usageRows empty = %+v", got)
	}
	notes := usageNotes(u)
	if len(notes) != 2 || notes[0] != "部分模型未配置价格，费用仅统计已知价格的部分。" ||
		notes[1] != "仅统计最近 90 天、最多 200 个会话的用量，其余未计入。" {
		t.Fatalf("usageNotes = %q", notes)
	}
	if got := usageNotes(&remoteclient.UsageResult{Sessions: 1, CostKnown: true}); len(got) != 0 {
		t.Fatalf("usageNotes clean = %q", got)
	}
}

// TestProtoSettingsUsage drives the usage tab: an older desktop keeps the
// explanatory fallback, a capable one shows loading, the empty state, and the
// real aggregate with its unpriced-model and truncation notes.
func TestProtoSettingsUsage(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	a.openSettings()
	tt := newTestWindow(t, a)
	tt.Frame()
	if err := tt.Click("页签用量"); err != nil {
		t.Fatalf("click 页签用量: %v", err)
	}
	tt.Frame()
	if !tt.HasText("远程用量统计尚未接入，手机端不显示估算数字。") || !tt.HasText("真实用量请回桌面端查看。") {
		t.Fatalf("usage tab lacks the old-desktop fallback: %q", tt.Texts())
	}

	a.caps.Set([]string{"yy_ask", "yy_usage"})
	tt.Frame()
	if !tt.HasText("正在读取远程工作区用量…") {
		t.Fatalf("usage tab lacks the loading note: %q", tt.Texts())
	}
	if tt.HasText("远程用量统计尚未接入") {
		t.Fatalf("capable desktop still shows the fallback: %q", tt.Texts())
	}

	a.usage.Set(&remoteclient.UsageResult{Sessions: 3, Turns: 7, InputTokens: 1234, OutputTokens: 56,
		CachedTokens: 10, ReasoningTokens: 5, CostMicros: 500000, CostKnown: false, ElapsedMS: 65000, Truncated: true})
	tt.Frame()
	for _, want := range []string{
		"总 Token", "1,290", "输入 / 输出", "1,234 / 56", "缓存 / 推理", "10 / 5",
		"费用", "$0.50 + 部分未知", "会话 / 回合", "3 个会话 · 7 轮", "耗时", "1m 05s",
		"部分模型未配置价格，费用仅统计已知价格的部分。",
		"仅统计最近 90 天、最多 200 个会话的用量，其余未计入。",
		"仅统计远程工作区内的会话；本地会话与 side 会话不计入。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("usage tab lacks %q: %q", want, tt.Texts())
		}
	}

	a.usage.Set(&remoteclient.UsageResult{})
	tt.Frame()
	if !tt.HasText("远程工作区还没有可统计的用量。") {
		t.Fatalf("usage tab lacks the empty state: %q", tt.Texts())
	}
	if tt.HasText("总 Token") || tt.HasText("部分模型未配置价格") {
		t.Fatalf("empty usage tab shows rows or notes: %q", tt.Texts())
	}

	a.usageErr.Set("读取用量失败：usage timed out")
	tt.Frame()
	if !tt.HasText("读取用量失败：usage timed out") {
		t.Fatalf("usage tab lacks the error note: %q", tt.Texts())
	}
}

// TestProtoSettingsWorkspace drives the general tab's read-only workspace:
// an older desktop keeps the note, a capable one shows the git summary, the
// not-a-repository empty state and the top-level tree.
func TestProtoSettingsWorkspace(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("sessions")
	a.openSettings()
	tt := newTestWindow(t, a)
	tt.Frame()
	if !tt.HasText("手机端只读展示桌面端的远程工作区；切换工作区、工作树与文件改动请在桌面端操作。") {
		t.Fatalf("workspace section lacks the old-desktop note: %q", tt.Texts())
	}
	if tt.HasText("顶层目录") || tt.HasText("不是 git 仓库") {
		t.Fatalf("workspace section shows workspace data without capabilities: %q", tt.Texts())
	}

	a.caps.Set([]string{"yy_ask", "yy_ws_git", "yy_ws_tree"})
	tt.Frame()
	if !tt.HasText("正在读取 Git 状态…") || !tt.HasText("正在读取文件树…") {
		t.Fatalf("workspace section lacks loading notes: %q", tt.Texts())
	}
	if tt.HasText("手机端只读展示桌面端的远程工作区；切换工作区、工作树与文件改动请在桌面端操作。") {
		t.Fatalf("capable desktop still shows the old note: %q", tt.Texts())
	}

	a.wsGit.Set(&remoteclient.WSGitResult{IsRepo: true, Branch: "main", Dirty: 2, Ahead: 1, Behind: 3,
		Commit: "abc123", Subject: "fix: thing", At: "2026-12-29T10:00:00+08:00", Upstream: true})
	a.wsTree.Set(&remoteclient.WSTreeResult{Path: "", Depth: 1, Truncated: true, Entries: []remoteclient.WSTreeEntry{
		{Path: "README.md"}, {Path: "src", Dir: true},
	}})
	tt.Frame()
	for _, want := range []string{
		"分支", "main", "状态", "2 个未提交改动", "同步", "领先 1 · 落后 3",
		"最近提交", "abc123 · fix: thing · 2026-12-29",
		"顶层目录", "README.md", "src/", "仅显示部分条目。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("workspace section lacks %q: %q", want, tt.Texts())
		}
	}

	// A workspace that is not a git repository shows its empty state instead
	// of an error.
	a.wsGit.Set(&remoteclient.WSGitResult{IsRepo: false})
	a.wsTree.Set(&remoteclient.WSTreeResult{})
	tt.Frame()
	if !tt.HasText("不是 git 仓库") || !tt.HasText("工作区为空或没有可显示的条目。") {
		t.Fatalf("workspace section lacks the empty states: %q", tt.Texts())
	}
	if tt.HasText("分支") || tt.HasText("顶层目录") {
		t.Fatalf("empty workspace still shows rows: %q", tt.Texts())
	}
}
