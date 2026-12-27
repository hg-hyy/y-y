package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"yy/internal/remoteclient"
)

func TestClassifyTurnError(t *testing.T) {
	cases := []struct {
		name           string
		msg, code      string
		retryable      bool
		kind           string
		retry, canSwap bool
	}{
		{"quota code", "HTTP 429", remoteclient.ErrCodeQuota, false, "quota", false, true},
		{"quota text", "You exceeded your current quota, please check your plan", "", false, "quota", false, true},
		{"rate limit code", "HTTP 429 Too Many Requests", remoteclient.ErrCodeRateLimit, true, "rate_limit", true, true},
		{"rate limit text", "429 rate limit exceeded, try again later", "", false, "rate_limit", true, true},
		{"interrupt", "context canceled", "", false, "interrupt", true, false},
		{"transient", "bad gateway", remoteclient.ErrCodeTransient, true, "transient", true, false},
		{"retryable other", "upstream timeout", "", true, "transient", true, false},
		{"other", "tool returned an error", "", false, "other", false, false},
	}
	for _, tc := range cases {
		kind, retry, canSwap := classifyTurnError(tc.msg, tc.code, tc.retryable)
		if kind != tc.kind || retry != tc.retry || canSwap != tc.canSwap {
			t.Errorf("%s: classify = (%q, %v, %v), want (%q, %v, %v)", tc.name, kind, retry, canSwap, tc.kind, tc.retry, tc.canSwap)
		}
	}
}

func TestHandleEventStatusToolArtifact(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventStatus, Phase: "retrying"})
	if !strings.Contains(a.status.Peek(), "重试") {
		t.Fatalf("status after retrying = %q", a.status.Peek())
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventStatus, Phase: "running", Text: "正在运行测试"})
	if a.status.Peek() != "正在运行测试" {
		t.Fatalf("status with text = %q", a.status.Peek())
	}

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolCall, CallID: "c1", Tool: "write_file", Lead: "write_file", Strong: "note.md"})
	ls := a.lines.Peek()
	if len(ls) != 1 || ls[0].kind != "tool" || ls[0].callID != "c1" || !strings.HasPrefix(ls[0].text, "· ") {
		t.Fatalf("tool line after call = %+v", ls)
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolResult, CallID: "c1", Text: "Wrote 12 bytes to note.md"})
	ls = a.lines.Peek()
	if len(ls) != 1 || !strings.Contains(ls[0].result, "Wrote 12 bytes") {
		t.Fatalf("tool line after result = %+v", ls)
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolEnd, CallID: "c1"})
	ls = a.lines.Peek()
	if len(ls) != 1 || !ls[0].done || !strings.HasPrefix(ls[0].text, "✓ ") {
		t.Fatalf("tool line after end = %+v", ls)
	}

	a.handleEvent(remoteclient.Event{
		Type: remoteclient.EventArtifact, Path: "/w/note.md", Name: "note.md",
		Action: "Created", Size: 12345, Preview: "# hi",
	})
	ls = a.lines.Peek()
	if len(ls) != 2 || ls[1].kind != "artifact" || ls[1].path != "/w/note.md" || ls[1].name != "note.md" ||
		ls[1].action != "Created" || ls[1].size != 12345 || ls[1].preview != "# hi" {
		t.Fatalf("artifact line = %+v", ls)
	}
	if actionLabel("Created") != "新建" || actionLabel("Updated") != "更新" || formatSize(12345) != "12.1 KB" {
		t.Fatalf("labels: %q %q %q", actionLabel("Created"), actionLabel("Updated"), formatSize(12345))
	}
	// The same card repeated back to back is not added twice.
	a.handleEvent(remoteclient.Event{
		Type: remoteclient.EventArtifact, Path: "/w/note.md", Name: "note.md",
		Action: "Created", Size: 12345, Preview: "# hi",
	})
	if got := len(a.lines.Peek()); got != 2 {
		t.Fatalf("duplicate artifact card added: %d lines", got)
	}

	// The phone's own message is echoed once, not twice.
	a.pendingUserEcho = "hello"
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "hello"})
	if a.pendingUserEcho != "" || len(a.lines.Peek()) != 2 {
		t.Fatalf("echo dedupe: pending=%q lines=%d", a.pendingUserEcho, len(a.lines.Peek()))
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "hello"})
	if n := len(a.lines.Peek()); n != 3 || a.lines.Peek()[n-1].kind != "user" {
		t.Fatalf("second user event not appended: %+v", a.lines.Peek())
	}
}

func TestHandleTurnError429Dialog(t *testing.T) {
	// A client that is never reached lets the model picker open without a
	// desktop, so the dialog's switch action can be checked here.
	c, err := remoteclient.New(remoteclient.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.setClient(c)
	a.sessionID.Set("s1")

	a.handleEvent(remoteclient.Event{
		Type: remoteclient.EventError,
		Err:  "HTTP 429: rate limit exceeded, try again later", Code: remoteclient.ErrCodeRateLimit, Retryable: true,
	})
	if !a.errOpen.Peek() || a.errSig.Peek() == nil {
		t.Fatal("429 error did not open the error dialog")
	}
	info := a.errSig.Peek()
	if !strings.Contains(info.Title, "429") || !strings.Contains(info.Text, "rate limit") {
		t.Fatalf("429 dialog = %+v", info)
	}
	labels := actionLabels(info)
	for _, want := range []string{"切换模型", "重试上一条", "知道了"} {
		if !hasLabel(labels, want) {
			t.Fatalf("429 dialog actions = %v, want %q", labels, want)
		}
	}
	if ls := a.lines.Peek(); len(ls) != 1 || ls[0].kind != "error" {
		t.Fatalf("error line = %+v", ls)
	}
	// The switch action closes the error dialog and opens the model picker.
	clickAction(t, info, "切换模型")
	if !a.modelOpen.Peek() || a.errOpen.Peek() {
		t.Fatalf("after 切换模型: modelOpen=%v errOpen=%v", a.modelOpen.Peek(), a.errOpen.Peek())
	}
	waitFor(t, "model list failure shown in picker", func() bool { return a.modelErr.Peek() != "" })
	a.modelOpen.Set(false)

	// Quota errors cannot be fixed by retrying; only switching model helps.
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventError, Err: "You exceeded your current quota", Code: remoteclient.ErrCodeQuota})
	info = a.errSig.Peek()
	if info == nil || info.Title != "模型额度不足" {
		t.Fatalf("quota dialog = %+v", info)
	}
	labels = actionLabels(info)
	if !hasLabel(labels, "切换模型") || hasLabel(labels, "重试上一条") {
		t.Fatalf("quota dialog actions = %v, want switch only", labels)
	}
}

func TestNotifyBackgroundKinds(t *testing.T) {
	a := newApp()
	var log noteLog
	a.noteFn = log.fn
	a.sessionID.Set("s1")
	a.sessionTitle.Set("Chat")
	a.foreground.Store(false)

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})
	n, ok := log.find("done")
	if !ok || n.title != "yy 任务完成" || n.sid != "s1" || n.body == "" {
		t.Fatalf("done note = %+v (ok=%v)", n, ok)
	}

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventApprovalRequest, ApprovalID: "ap1", Tool: "yy_bash", Summary: "echo hi"})
	n, ok = log.find("approval")
	if !ok || !strings.Contains(n.title, "等待审批") || !strings.Contains(n.body, "echo hi") || n.sid != "s1" {
		t.Fatalf("approval note = %+v (ok=%v)", n, ok)
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventApprovalAnswer, ApprovalID: "ap1"})
	if a.ap.Peek() != nil {
		t.Fatal("approval answer did not clear the card")
	}

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventAskUser, AskID: "q1", Question: "Which color?"})
	if !hasNote(&log, "在等你回答") {
		t.Fatalf("ask note missing: %+v", log.all())
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventAskUserAnswer, AskID: "q1"})
	if a.ask.Peek() != nil {
		t.Fatal("ask answer did not clear the card")
	}

	before := len(log.all())
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventError, Err: "HTTP 429 rate limit", Code: remoteclient.ErrCodeRateLimit, Retryable: true})
	notes := log.all()
	if len(notes) != before+1 || notes[len(notes)-1].kind != "error" || !strings.Contains(notes[len(notes)-1].title, "429") {
		t.Fatalf("error notes = %+v", notes)
	}
	a.closeErr()

	// A turn that errored does not also announce "task done".
	before = len(log.all())
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})
	if got := len(log.all()); got != before {
		t.Fatalf("done note sent after an errored turn: %+v", log.all()[before:])
	}

	// While the app is in front, notifications stay quiet.
	a.foreground.Store(true)
	before = len(log.all())
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})
	if got := len(log.all()); got != before {
		t.Fatalf("notification sent in the foreground: %+v", log.all()[before:])
	}
}

func hasNote(l *noteLog, sub string) bool {
	for _, n := range l.all() {
		if strings.Contains(n.title, sub) {
			return true
		}
	}
	return false
}

func TestNoteIDRoundTrip(t *testing.T) {
	id := noteID("done", "chat-1")
	if id != "yy-done-chat-1" {
		t.Fatalf("note id = %q", id)
	}
	if sid := sidFromNoteID(id); sid != "chat-1" {
		t.Fatalf("sid = %q, want chat-1", sid)
	}
	if sid := sidFromNoteID("other"); sid != "" {
		t.Fatalf("sid of foreign id = %q", sid)
	}
}

func TestKeepRunningDuringTurn(t *testing.T) {
	a := newApp()
	acquired, released := 0, 0
	a.keepFn = func(reason string) func() {
		acquired++
		return func() { released++ }
	}
	a.setTurnBusy(true)
	a.setTurnBusy(true)
	if acquired != 1 || !a.turnBusy.Peek() {
		t.Fatalf("acquire on busy = %d, busy=%v", acquired, a.turnBusy.Peek())
	}
	a.setTurnBusy(false)
	if released != 1 || a.turnBusy.Peek() {
		t.Fatalf("release on idle = %d, busy=%v", released, a.turnBusy.Peek())
	}
	a.releaseKeep()
	if released != 1 {
		t.Fatalf("second release ran the stopper again: %d", released)
	}
	a.setTurnBusy(true)
	if acquired != 2 {
		t.Fatalf("re-acquire = %d, want 2", acquired)
	}
	a.setTurnBusy(false)
}

func TestConnectionLostShowsDialogAndNotifies(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	c, err := remoteclient.New(remoteclient.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.setClient(c)
	a.sessionID.Set("s1")
	a.sessionTitle.Set("Chat")
	a.screen.Set("chat")
	a.turnBusy.Set(true)
	var log noteLog
	a.noteFn = log.fn
	a.foreground.Store(false)

	a.connectionLost(a.gen.Load(), c, "s1", errors.New("dial tcp: connection refused"))
	info := a.errSig.Peek()
	if !a.errOpen.Peek() || info == nil || info.Title != "连接中断" {
		t.Fatalf("connectionLost dialog = %v %+v", a.errOpen.Peek(), info)
	}
	labels := actionLabels(info)
	for _, want := range []string{"重试", "重新配对", "知道了"} {
		if !hasLabel(labels, want) {
			t.Fatalf("actions = %v, want %q", labels, want)
		}
	}
	if a.turnBusy.Peek() {
		t.Fatal("turn still busy after the connection was lost")
	}
	n, ok := log.find("interrupt")
	if !ok || n.kind != "interrupt" || n.sid != "s1" {
		t.Fatalf("interrupt note = %+v (ok=%v)", n, ok)
	}
	if !strings.Contains(a.status.Peek(), "连接中断") {
		t.Fatalf("status = %q", a.status.Peek())
	}
}

func TestSendFailureDialogAndRetry(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	c, err := remoteclient.New(remoteclient.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.setClient(c)
	a.sessionID.Set("s1")
	a.screen.Set("chat")
	var log noteLog
	a.noteFn = log.fn
	a.foreground.Store(false)

	a.sendText("hello")
	waitFor(t, "send failure dialog", func() bool { return !a.turnBusy.Peek() && a.errOpen.Peek() })
	info := a.errSig.Peek()
	if info == nil || info.Title != "发送失败" {
		t.Fatalf("send failure dialog = %+v", info)
	}
	if !hasLabel(actionLabels(info), "重试") {
		t.Fatalf("send failure actions = %v", actionLabels(info))
	}
	if _, ok := log.find("error"); !ok {
		t.Fatalf("send failure did not notify: %+v", log.all())
	}
	if a.pendingUserEcho != "" {
		t.Fatalf("pendingUserEcho left = %q", a.pendingUserEcho)
	}
	if countKind(a.lines.Peek(), "user") != 1 {
		t.Fatalf("user lines = %+v", a.lines.Peek())
	}

	// Retrying from the dialog sends the same prompt again.
	a.retryLast()
	waitFor(t, "retry failure dialog", func() bool {
		return !a.turnBusy.Peek() && a.errOpen.Peek() && countKind(a.lines.Peek(), "user") == 2
	})
	if !strings.Contains(a.status.Peek(), "发送失败") {
		t.Fatalf("status after retry = %q", a.status.Peek())
	}
}

func TestSearchAndDrafts(t *testing.T) {
	a := newApp()
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "First chat"},
		{ID: "s2", Title: "Second chat"},
	})
	if got := a.visibleSessions(); len(got) != 2 {
		t.Fatalf("all sessions = %+v", got)
	}
	a.query.Set("SECOND")
	if got := a.visibleSessions(); len(got) != 1 || got[0].ID != "s2" {
		t.Fatalf("filtered sessions = %+v", got)
	}
	a.query.Set("   ")
	if got := a.visibleSessions(); len(got) != 2 {
		t.Fatalf("blank query sessions = %+v", got)
	}

	a.screen.Set("chat")
	a.sessionID.Set("s1")
	a.draft.Set("draft one")
	a.storeDraft()
	a.sessionID.Set("s2")
	a.draft.Set("draft two")
	a.storeDraft()
	a.restoreDraft("s1")
	if a.draft.Peek() != "draft one" {
		t.Fatalf("draft s1 = %q", a.draft.Peek())
	}
	a.restoreDraft("s2")
	if a.draft.Peek() != "draft two" {
		t.Fatalf("draft s2 = %q", a.draft.Peek())
	}
	a.restoreDraft("unknown")
	if a.draft.Peek() != "" {
		t.Fatalf("draft unknown = %q", a.draft.Peek())
	}
}

func TestErrDialogViewButtons(t *testing.T) {
	a := newApp()
	tt := newTestWindow(t, a)
	a.showErr("模型请求被限流（429）", "HTTP 429", errAction{Label: "切换模型"}, errAction{Label: "重试上一条"}, errAction{Label: "知道了"})
	tt.Frame()
	for _, want := range []string{"模型请求被限流（429）", "HTTP 429", "切换模型", "重试上一条", "知道了"} {
		if !tt.HasText(want) {
			t.Fatalf("error dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatalf("click 知道了: %v", err)
	}
	tt.Frame()
	if a.errOpen.Peek() {
		t.Fatal("dialog stayed open after 知道了")
	}
}

func actionLabels(info *errInfo) []string {
	var out []string
	for _, act := range info.Actions {
		out = append(out, act.Label)
	}
	return out
}

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

func clickAction(t *testing.T, info *errInfo, label string) {
	t.Helper()
	for _, act := range info.Actions {
		if act.Label == label {
			if act.Fn == nil {
				t.Fatalf("action %q has no handler", label)
			}
			act.Fn()
			return
		}
	}
	t.Fatalf("action %q not found in %v", label, actionLabels(info))
}

func countKind(ls []chatLine, kind string) int {
	n := 0
	for _, ln := range ls {
		if ln.kind == kind {
			n++
		}
	}
	return n
}
