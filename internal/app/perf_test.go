package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// 120Hz frame budgets. frame120 is one refresh at 120Hz, the hard gate
// frame budgets are measured against; frameTarget keeps a margin for
// present, compositing and GC, and is what optimizations aim for.
const (
	frame120    = 8333 * time.Microsecond
	frameTarget = 6 * time.Millisecond
)

// TestLongConversationFrameTime renders a chat with 240 turns and checks a
// frame stays inside a generous budget, so a leak or accidental O(n^2) work
// in the list or ticker is caught in CI.
func TestLongConversationFrameTime(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// Fill the chat with 200 exchanges directly in its turns.
	for i := 0; i < 120; i++ {
		u := a.newTurn(true)
		u.text.Set(fmt.Sprintf("question %d: %s", i, "some repeated words to make the message realistic"))
		r := a.newTurn(false)
		r.text.Set(fmt.Sprintf("answer %d: %s", i, "a reasonably long answer that wraps over a few lines in the thread"))
		r.done.Set(true)
	}
	// The first frame lays out every turn; later frames should be cheap.
	start := time.Now()
	tt.Frame()
	first := time.Since(start)
	start = time.Now()
	tt.Frame()
	next := time.Since(start)
	if first > 8*time.Second {
		t.Fatalf("laying out a 240-turn chat took %s, want under 8s", first)
	}
	if next > 500*time.Millisecond {
		t.Fatalf("a settled frame of a 240-turn chat takes %s, want under 500ms", next)
	}
	t.Logf("240-turn frame time: first %s, next %s", first, next)
}

// writeLongChat writes a persisted chat shaped like a long working session:
// every turn has a question, a tool call (a shell command, a read, or a
// write or edit of a real file), its result and a Markdown answer. It is the
// shape the switch path rebuilds when a chat is opened again.
func writeLongChat(t *testing.T, sid string, turns int) {
	t.Helper()
	dir := sessionDirOf(t, sid)
	file := filepath.Join(t.TempDir(), "artifact.go")
	var source strings.Builder
	source.WriteString("package sample\n\n")
	for line := 0; line < 300; line++ {
		fmt.Fprintf(&source, "// line %d: a comment that explains the sample value and its fallback path\n", line)
	}
	source.WriteString("func main() {}\n")
	writeTestFile(t, file, source.String())
	var written strings.Builder
	written.WriteString("package sample\n\n")
	for line := 0; line < 80; line++ {
		fmt.Fprintf(&written, "// written line %d: a comment that explains the sample value and its fallback path\n", line)
	}
	written.WriteString("func main() {}\n")
	var items []map[string]any
	for i := 0; i < turns; i++ {
		items = append(items, map[string]any{
			"Role":     "user",
			"Contents": []map[string]any{{"Type": "text", "Text": fmt.Sprintf("question %d: why does the build fail on the release branch?", i)}},
		})
		callID := fmt.Sprintf("call_%d", i)
		var calls []map[string]any
		var results []map[string]any
		for k := 0; k < 3; k++ {
			id := fmt.Sprintf("%s_%d", callID, k)
			var name, args, result string
			switch (i*3 + k) % 4 {
			case 0:
				name = "bash"
				args = `{"command":"go test ./internal/app -run TestBuild -count=1","description":"Run the build tests"}`
				result = strings.Repeat("ok  \tyy/internal/app\t0.412s\n", 6)
			case 1:
				name = "read_file"
				args = fmt.Sprintf(`{"path":%q}`, file)
				result = strings.Repeat("line of the file with some text in it\n", 8)
			case 2:
				name = "write_file"
				args = fmt.Sprintf(`{"path":%q,"content":%q}`, file, written.String())
				result = "Wrote 30 bytes to the file. It is a new file."
			default:
				name = "edit_file"
				oldText := strings.Join(strings.Split(written.String(), "\n")[:20], "\n")
				newText := strings.Replace(oldText, "written line 0", "edited line 0", 1)
				args = fmt.Sprintf(`{"path":%q,"old_text":%q,"new_text":%q}`, file, oldText, newText)
				result = "Edited file: replaced 1 line."
			}
			calls = append(calls, map[string]any{
				"Type": "functionCall", "CallID": id, "Name": name, "Arguments": args, "InformationalOnly": false,
			})
			results = append(results, map[string]any{
				"Type": "functionResult", "CallID": id, "Result": result,
			})
		}
		items = append(items, map[string]any{
			"Role":     "assistant",
			"ID":       fmt.Sprintf("a%d", i),
			"Contents": calls,
		})
		items = append(items, map[string]any{
			"Role":     "tool",
			"Contents": results,
		})
		var reply strings.Builder
		fmt.Fprintf(&reply, "## Answer %d\n\nHere is what the failure means and how to fix it.\n\n", i)
		for k := 0; k < 8; k++ {
			fmt.Fprintf(&reply, "- point %d: the configuration reads `internal/config.go` and compares values against the expected table; the fallback path handles missing keys.\n", k)
		}
		reply.WriteString("\nThe release job sets the same values in its environment, so a mismatch there is reported before the tests start and the build stops with the first failing package named in the log.\n")
		reply.WriteString("\n```go\nfunc example() error {\n\treturn nil\n}\n```\n\n| column | meaning |\n|---|---|\n| key | value |\n")
		items = append(items, map[string]any{
			"Role":     "assistant",
			"ID":       fmt.Sprintf("b%d", i),
			"Contents": []map[string]any{{"Type": "text", "Text": reply.String()}},
		})
	}
	raw, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("long chat %s: %d bytes, %d turns", sid, len(raw), turns)
	writeTestFile(t, dir+"/transcript.json", string(raw))
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "Long", Turn: turns, UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// waitTurns pumps frames until the chat on show holds want turns: a long
// chat's cold open reads its transcript in the background and fills them
// when the read lands.
func waitTurns(t *testing.T, tt *ui.Tester, a *app, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(a.turns.Peek()) != want {
		if !time.Now().Before(deadline) {
			t.Fatalf("chat shows %d turns, want %d", len(a.turns.Peek()), want)
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

// TestLongConversationSwitchIsFast opens a long persisted chat, then
// switches into it again from a small chat, and wants both the switch and
// the frame under budget: the first open reads the transcript once and lays
// out only the visible rows, and later switches reuse the loaded store.
func TestLongConversationSwitchIsFast(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	long := a.newConversation()
	small := a.newConversation()
	writeLongChat(t, long.sid, 24)
	writeLongChat(t, small.sid, 1)
	a.restoreSessions()
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch c.sid {
		case long.sid:
			cl = c
		case small.sid:
			cs = c
		}
	}
	if cl == nil || cs == nil {
		t.Fatalf("restored chats not found: %d", len(a.convs.Peek()))
	}

	// Warm the small chat so the first switch into the long one is the only
	// cold read.
	a.openConversationNow(cs)
	tt.Frame()

	start := time.Now()
	a.openConversationNow(cl)
	openFirst := time.Since(start)
	start = time.Now()
	tt.Frame()
	frameFirst := time.Since(start)
	waitTurns(t, tt, a, 48)
	if got := len(a.turns.Peek()); got != 48 {
		t.Fatalf("long chat shows %d turns, want 48", got)
	}
	firstStore := cl.store
	firstTurn := cl.turns[0]

	// A repeat switch reuses the loaded store and its turns: it takes the
	// lock again without rereading the transcript (best of five, so a busy
	// machine does not fail the timing while a switch that rereads and
	// reparses the 250 KB transcript fails the identity check).
	bestOpen, bestFrame := time.Hour, time.Hour
	for i := 0; i < 5; i++ {
		a.openConversationNow(cs)
		tt.Frame()
		start = time.Now()
		a.openConversationNow(cl)
		open := time.Since(start)
		if cl.store != firstStore || len(cl.turns) != 48 || cl.turns[0] != firstTurn {
			t.Fatal("switching back reread the transcript or rebuilt its turns instead of reusing the loaded store")
		}
		start = time.Now()
		tt.Frame()
		frame := time.Since(start)
		if open < bestOpen {
			bestOpen = open
		}
		if frame < bestFrame {
			bestFrame = frame
		}
	}
	firstOpenBudget := 2 * time.Second
	firstFrameBudget := 4 * time.Second
	repeatOpenBudget := 50 * time.Millisecond
	repeatFrameBudget := 200 * time.Millisecond
	if raceEnabled {
		firstOpenBudget *= 8
		firstFrameBudget *= 8
		repeatOpenBudget *= 10
		repeatFrameBudget *= 10
	}
	if openFirst > firstOpenBudget {
		t.Fatalf("first open of a 24-turn chat took %v, want under %v", openFirst, firstOpenBudget)
	}
	if frameFirst > firstFrameBudget {
		t.Fatalf("first frame of a 24-turn chat took %v, want under %v", frameFirst, firstFrameBudget)
	}
	if bestOpen > repeatOpenBudget {
		t.Fatalf("switching back into a 24-turn chat took %v, want under %v", bestOpen, repeatOpenBudget)
	}
	if bestFrame > repeatFrameBudget {
		t.Fatalf("frame after switching back took %v, want under %v", bestFrame, repeatFrameBudget)
	}
	t.Logf("24-turn switch: first open %s, first frame %s; repeat open %s, repeat frame %s",
		openFirst, frameFirst, bestOpen, bestFrame)
}

// TestTurnsFromStoreIsFast rebuilds a 24-turn chat's turns from its loaded
// transcript and wants each rebuild under budget: steps are described once,
// file diffs wait for the row that shows them, and the chat's snapshots are
// listed once for all its artifacts.
func TestTurnsFromStoreIsFast(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	created := a.newConversation()
	writeLongChat(t, created.sid, 24)
	a.restoreSessions()
	var conv *conversation
	for _, c := range a.convs.Peek() {
		if c.sid == created.sid {
			conv = c
		}
	}
	if conv == nil {
		t.Fatal("restored chat not found")
	}
	st := a.ensureStore(conv)
	if st == nil {
		t.Fatal("long chat has no store")
	}
	if got := a.turnsFromStore(conv, st); len(got) != 48 {
		t.Fatalf("turnsFromStore built %d turns, want 48", len(got))
	}
	// Best of five batches of ten: one stalled batch must not fail the test.
	best := time.Hour
	for batch := 0; batch < 5; batch++ {
		start := time.Now()
		for i := 0; i < 10; i++ {
			turns := a.turnsFromStore(conv, st)
			if len(turns) != 48 {
				t.Fatalf("turnsFromStore built %d turns, want 48", len(turns))
			}
			if batch == 0 && i == 0 {
				// A file call's diff is read when its row or card shows it,
				// not while the chat's turns are rebuilt.
				checked := 0
				for _, tr := range turns {
					for _, stp := range tr.steps.Peek() {
						if stp.tool != "write_file" && stp.tool != "edit_file" {
							continue
						}
						checked++
						if d := stp.detail.Peek(); d.pending == nil || d.File != "" {
							t.Fatalf("step %s read its file change during the rebuild: file=%q pending=%v", stp.tool, d.File, d.pending != nil)
						}
					}
				}
				if checked == 0 {
					t.Fatal("the rebuilt chat has no file steps")
				}
			}
		}
		if d := time.Since(start); d < best {
			best = d
		}
	}
	budget := 250 * time.Millisecond
	if raceEnabled {
		budget = 2500 * time.Millisecond
	}
	if best > budget {
		t.Fatalf("10 rebuilds of a 24-turn chat took %v, want under %v", best, budget)
	}
	t.Logf("turnsFromStore: 10 rebuilds in %s (%s each)", best, best/10)
}

// conversationSIDs lists the sids of a chat list, for order comparisons.
func conversationSIDs(cs []*conversation) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.sid)
	}
	return out
}

// TestChatListOrderUsesCachedMeta checks that ordering the chat lists uses
// the meta cached on each chat instead of reading and verifying meta.json
// per chat: with 60 chats restored, rewriting every meta.json on disk with
// the reverse order must not reorder the global list (refreshChats) or a
// project's list (chatsIn). A return to per-chat disk reads reorders both
// and fails here.
func TestChatListOrderUsesCachedMeta(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	const total = 60
	const inProject = 30
	now := time.Now()
	for i := 0; i < total; i++ {
		writeSearchSession(t, fmt.Sprintf("s-order-%02d", i), fmt.Sprintf("Order chat %02d", i), false,
			now.Add(-time.Duration(i)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"hello"}]}`)
	}
	a.restoreSessions()
	p := a.newProject("Order project", t.TempDir())
	for _, c := range a.convs.Peek() {
		if !strings.HasPrefix(c.sid, "s-order-") {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(c.sid, "s-order-%02d", &n); err != nil {
			t.Fatalf("sid %q: %v", c.sid, err)
		}
		if n < inProject {
			c.proj = p.id
		}
	}
	a.refreshChats()
	wantGlobal := conversationSIDs(a.chats.Peek())
	wantProject := conversationSIDs(a.chatsIn(p.id))
	if len(wantGlobal) != total-inProject || len(wantProject) != inProject {
		t.Fatalf("lists hold %d global and %d project chats, want %d and %d",
			len(wantGlobal), len(wantProject), total-inProject, inProject)
	}
	// Rewrite every meta.json behind the app's back, reversing the order.
	for i := 0; i < total; i++ {
		dir := sessionDirOf(t, fmt.Sprintf("s-order-%02d", i))
		updated := now.Add(-time.Duration(total-1-i) * time.Minute)
		if err := transcript.WriteMeta(dir, transcript.Meta{
			Title: fmt.Sprintf("Order chat %02d", i), Turn: 1, CreatedAt: updated, UpdatedAt: updated,
		}); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshChats()
	if got := conversationSIDs(a.chats.Peek()); !slices.Equal(got, wantGlobal) {
		t.Fatalf("refreshChats reordered the global list from disk:\n got %v\nwant %v", got, wantGlobal)
	}
	if got := conversationSIDs(a.chatsIn(p.id)); !slices.Equal(got, wantProject) {
		t.Fatalf("chatsIn reordered the project list from disk:\n got %v\nwant %v", got, wantProject)
	}
	if got := a.latestChat(p.id); got == nil || got.sid != wantProject[0] {
		t.Fatalf("latestChat = %v, want %s", got, wantProject[0])
	}
}

// TestChatSwitchIsFastWithManyChats switches between a chat in no project and
// a 40-turn chat in a project while 200 other chats sit in the lists. The
// switch, the list refresh, the project's list and the frame must all stay
// under budget: a chat list refresh reads the cached meta, not one
// meta.json per chat.
func TestChatSwitchIsFastWithManyChats(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	const others = 200
	now := time.Now()
	for i := 0; i < others; i++ {
		writeSearchSession(t, fmt.Sprintf("s-many-%03d", i), fmt.Sprintf("Many chat %03d", i), false,
			now.Add(-time.Duration(i+1)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"hello"}]}`)
	}
	long := a.newConversation()
	writeLongChat(t, long.sid, 40)
	a.restoreSessions()

	p := a.newProject("Many project", t.TempDir())
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch {
		case c.sid == long.sid:
			c.proj = p.id
			cl = c
		case strings.HasPrefix(c.sid, "s-many-"):
			var n int
			if _, err := fmt.Sscanf(c.sid, "s-many-%03d", &n); err != nil {
				t.Fatalf("sid %q: %v", c.sid, err)
			}
			if n%2 == 0 {
				c.proj = p.id
			} else if cs == nil {
				cs = c
			}
		}
	}
	if cl == nil || cs == nil {
		t.Fatalf("restored chats not found: long=%v small=%v", cl, cs)
	}
	a.refreshChats()
	a.openConversationNow(cl)
	waitTurns(t, tt, a, 80)
	if got := len(a.turns.Peek()); got != 80 {
		t.Fatalf("long chat shows %d turns, want 80", got)
	}
	firstStore := cl.store
	firstTurn := cl.turns[0]
	a.openConversationNow(cs)
	tt.Frame()

	bestOpen, bestFrame, bestRefresh, bestProject := time.Hour, time.Hour, time.Hour, time.Hour
	for i := 0; i < 5; i++ {
		a.openConversationNow(cs)
		tt.Frame()
		start := time.Now()
		a.refreshChats()
		if d := time.Since(start); d < bestRefresh {
			bestRefresh = d
		}
		start = time.Now()
		if got := len(a.chatsIn(p.id)); got != others/2+1 {
			t.Fatalf("project chats = %d, want %d", got, others/2+1)
		}
		if d := time.Since(start); d < bestProject {
			bestProject = d
		}
		start = time.Now()
		a.openConversationNow(cl)
		open := time.Since(start)
		if cl.store != firstStore || len(cl.turns) != 80 || cl.turns[0] != firstTurn {
			t.Fatal("switching back rebuilt the long chat instead of reusing its loaded store and turns")
		}
		start = time.Now()
		tt.Frame()
		frame := time.Since(start)
		if open < bestOpen {
			bestOpen = open
		}
		if frame < bestFrame {
			bestFrame = frame
		}
	}
	openBudget, frameBudget, refreshBudget, projectBudget := 150*time.Millisecond, 300*time.Millisecond, 50*time.Millisecond, 50*time.Millisecond
	if raceEnabled {
		openBudget *= 10
		frameBudget *= 10
		refreshBudget *= 10
		projectBudget *= 10
	}
	if bestRefresh > refreshBudget {
		t.Fatalf("refreshChats with %d chats took %v, want under %v", others+1, bestRefresh, refreshBudget)
	}
	if bestProject > projectBudget {
		t.Fatalf("chatsIn with %d chats took %v, want under %v", others/2+1, bestProject, projectBudget)
	}
	if bestOpen > openBudget {
		t.Fatalf("switching into a 40-turn chat with %d other chats took %v, want under %v", others, bestOpen, openBudget)
	}
	if bestFrame > frameBudget {
		t.Fatalf("frame after switching took %v, want under %v", bestFrame, frameBudget)
	}
	t.Logf("many-chat switch (%d chats): refreshChats %s, chatsIn %s, switch open %s, frame %s",
		others+1, bestRefresh, bestProject, bestOpen, bestFrame)
}

// TestChatSwitchFrame120Hz is the 120Hz gate for switching chats with a
// long chat open and many chats in the sidebar: the switch and the frame
// after it must each fit one 120Hz refresh (best of five), so a sidebar
// ordering or render that reads disk or re-shapes rows cannot come back.
func TestChatSwitchFrame120Hz(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	const others = 150
	now := time.Now()
	for i := 0; i < others; i++ {
		writeSearchSession(t, fmt.Sprintf("s-hz-%03d", i), fmt.Sprintf("Hz chat %03d", i), false,
			now.Add(-time.Duration(i+1)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"hello"}]}`)
	}
	long := a.newConversation()
	writeLongChat(t, long.sid, 24)
	a.restoreSessions()
	p := a.newProject("Hz project", t.TempDir())
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch {
		case c.sid == long.sid:
			c.proj = p.id
			cl = c
		case strings.HasPrefix(c.sid, "s-hz-") && cs == nil && c.proj == 0:
			// A chat outside the project: switching to it crosses projects
			// and refreshes the whole sidebar, the path that once read one
			// meta.json per chat on every switch.
			cs = c
		}
	}
	if cl == nil || cs == nil {
		t.Fatalf("restored chats not found: long=%v small=%v", cl, cs)
	}
	a.refreshChats()
	// Warm both chats so the gate measures the warm switch, not the first
	// read of a transcript (the cold open is its own case).
	a.openConversationNow(cl)
	waitTurns(t, tt, a, 48)
	a.openConversationNow(cs)
	tt.Frame()
	if len(cl.turns) == 0 {
		t.Fatal("the long chat opened with no turns")
	}

	bestOpen, bestFrame := time.Hour, time.Hour
	for i := 0; i < 5; i++ {
		start := time.Now()
		a.openConversationNow(cl)
		open := time.Since(start)
		start = time.Now()
		tt.Frame()
		frame := time.Since(start)
		if open < bestOpen {
			bestOpen = open
		}
		if frame < bestFrame {
			bestFrame = frame
		}
		a.openConversationNow(cs)
		tt.Frame()
	}
	a.openConversationNow(cl)
	tt.Frame()
	if a.projID.Peek() != p.id {
		t.Fatalf("after switching back the window is in project %d, want %d", a.projID.Peek(), p.id)
	}
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	if bestOpen > hard {
		t.Fatalf("switching into a warm 24-turn chat across projects with %d other chats took %v, want under %v (120Hz)", others, bestOpen, hard)
	}
	if bestFrame > hard {
		t.Fatalf("frame after the switch took %v, want under %v (120Hz)", bestFrame, hard)
	}
	t.Logf("120Hz switch (%d chats, 24 turns): open %s, frame %s (target %s)", others+1, bestOpen, bestFrame, frameTarget)
}

// TestChatSwitchShapesNearbyRows locks the thread list's overscan: switching
// to a 24-turn chat mounts the rows in view plus one on each side and shapes
// 47 texts. The default two overscan rows shaped 91 and laid out twice the
// nodes, slowing every switch frame.
func TestChatSwitchShapesNearbyRows(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	long := a.newConversation()
	small := a.newConversation()
	writeLongChat(t, long.sid, 24)
	writeLongChat(t, small.sid, 1)
	a.restoreSessions()
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch c.sid {
		case long.sid:
			cl = c
		case small.sid:
			cs = c
		}
	}
	if cl == nil || cs == nil {
		t.Fatal("restored chats not found")
	}
	a.openConversationNow(cs)
	tt.Frame()
	a.openConversationNow(cl)
	waitTurns(t, tt, a, 48)
	for i := 0; i < 3; i++ {
		a.openConversationNow(cs)
		tt.Frame()
		before := tt.Stats()
		a.openConversationNow(cl)
		tt.Frame()
		after := tt.Stats()
		if d := after.Shaped - before.Shaped; d > 64 {
			t.Fatalf("switch %d shaped %d texts, want at most 64 (rows in view plus one overscan row each side)", i, d)
		}
	}
}

// TestLongChatScrollFramesUnder120Hz scrolls a 240-turn chat and checks each
// scroll's frame stays inside one 120Hz refresh: the virtual list must lay
// out only the rows that come into view.
func TestLongChatScrollFramesUnder120Hz(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	for i := 0; i < 120; i++ {
		u := a.newTurn(true)
		u.text.Set(fmt.Sprintf("question %d: %s", i, "some repeated words to make the message realistic"))
		r := a.newTurn(false)
		r.text.Set(fmt.Sprintf("answer %d: %s", i, "a reasonably long answer that wraps over a few lines in the thread"))
		r.done.Set(true)
	}
	tt.Frame()
	at := ui.Point{X: 560, Y: 400}
	worst := time.Duration(0)
	for i := 0; i < 12; i++ {
		start := time.Now()
		tt.Scroll(at, 0, -240)
		if d := time.Since(start); d > worst {
			worst = d
		}
	}
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	if worst > hard {
		t.Fatalf("worst scroll frame of a 240-turn chat took %v, want under %v (120Hz)", worst, hard)
	}
	t.Logf("240-turn scroll worst frame: %s (target %s)", worst, frameTarget)
}

// TestStreamingFramesUnder120Hz streams a reply in many small chunks and
// times every frame the window draws while the text grows: the p95 frame
// must stay inside the 120Hz target (6ms) and the worst inside the hard
// budget (8.333ms), so per-chunk work cannot creep back onto the render
// path.
func TestStreamingFramesUnder120Hz(t *testing.T) {
	isolateProfile(t)
	const chunks = 60
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		write := func(format string, args ...any) {
			fmt.Fprintf(w, format, args...)
			if fl != nil {
				fl.Flush()
			}
		}
		for i := 0; i < chunks; i++ {
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":"part %d with some words "},"finish_reason":null}]}`+"\n\n", i)
			time.Sleep(2 * time.Millisecond)
		}
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n")
		write("data: [DONE]\n\n")
	}))
	defer srv.Close()

	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "stream a long answer")
	deadline := time.Now().Add(10 * time.Second)
	var frames []time.Duration
	for time.Now().Before(deadline) {
		start := time.Now()
		tt.Frame()
		frames = append(frames, time.Since(start))
		turns := a.turns.Peek()
		if len(turns) >= 2 && turns[1].done != nil && turns[1].done.Peek() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	minFrames := 20
	if raceEnabled {
		// Under the race detector each frame is slower while the stream
		// finishes in the same 120ms, so fewer frames are sampled.
		minFrames = 10
	}
	if len(frames) < minFrames {
		t.Fatalf("only %d frames drawn while streaming, want at least %d", len(frames), minFrames)
	}
	sorted := slices.Clone(frames)
	slices.Sort(sorted)
	rank := func(pct int) time.Duration {
		i := (len(sorted)*pct+99)/100 - 1
		if i < 0 {
			i = 0
		}
		if i >= len(sorted) {
			i = len(sorted) - 1
		}
		return sorted[i]
	}
	p50, p95, p99, worst := rank(50), rank(95), rank(99), sorted[len(sorted)-1]
	hard, target := frame120, frameTarget
	if raceEnabled {
		hard, target = hard*10, target*10
	}
	t.Logf("streaming %d chunks / %d frames: p50 %s, p95 %s, p99 %s, worst %s", chunks, len(frames), p50, p95, p99, worst)
	// The gate is on p50 and p95 rather than the single worst frame: an OS
	// scheduling hiccup or GC pause can stretch an outlier on a busy CI
	// machine without a systemic regression, while a per-chunk cost shows
	// up across the distribution (see the 15ms-per-chunk mutation). Under
	// -race the instrumentation slows frames irregularly over a 120ms stream
	// (few samples, one outlier moves p95 by hundreds of ms), so the
	// distribution gate runs in the normal jobs and only the stall rule
	// below stays on for race.
	if !raceEnabled {
		if p95 > hard {
			t.Fatalf("p95 streaming frame took %v, want under %v (120Hz hard budget)", p95, hard)
		}
		if p50 > target {
			t.Fatalf("p50 streaming frame took %v, want under %v (120Hz target)", p50, target)
		}
	}
	// One frame stalling past 200ms is a visible freeze, well above the
	// scheduler/GC outliers seen on a loaded machine (tens of ms), and
	// catches a blocking call that swallows many chunks into one frame.
	stall := 200 * time.Millisecond
	if raceEnabled {
		stall *= 10
	}
	if worst > stall {
		t.Fatalf("a streaming frame stalled for %v, want under %v", worst, stall)
	}
}

// TestColdOpenLongChatDoesNotBlockWindow: opening a long chat for the first
// time reads its transcript, writes its meta and rebuilds its turns off the
// window's thread; the switch and the following frame must each fit one
// 120Hz refresh, and the turns must arrive shortly after.
func TestColdOpenLongChatDoesNotBlockWindow(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	long := a.newConversation()
	small := a.newConversation()
	writeLongChat(t, long.sid, 120)
	writeLongChat(t, small.sid, 1)
	a.restoreSessions()
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch c.sid {
		case long.sid:
			cl = c
		case small.sid:
			cs = c
		}
	}
	if cl == nil || cs == nil {
		t.Fatal("restored chats not found")
	}
	a.openConversationNow(cs)
	tt.Frame()

	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	start := time.Now()
	a.openConversationNow(cl)
	open := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	ready := time.Now()
	waitTurns(t, tt, a, 240)
	t.Logf("cold open 120 turns: open %s, first frame %s, content after %s", open, frame, time.Since(ready))
	if open > hard {
		t.Fatalf("cold open of a 120-turn chat took %v on the window's thread, want under %v (120Hz)", open, hard)
	}
	if frame > hard {
		t.Fatalf("frame right after the cold open took %v, want under %v (120Hz)", frame, hard)
	}
	if cl.store == nil || cl.lock == nil {
		t.Fatalf("the landed chat lacks its store or lock: store=%v lock=%v", cl.store != nil, cl.lock != nil)
	}
	if !tt.HasText("Answer 119") && !tt.HasText("question 119") {
		t.Fatalf("the long chat's last turns are not on show: %q", tt.Texts())
	}
}

// TestColdOpenStaleHydrateDropped: leaving a cold-opened long chat before
// its read lands keeps the chat on show untouched; the read's result is
// still kept for the long chat (its store and turns), and switching back
// reuses it instead of reading the transcript again.
func TestColdOpenStaleHydrateDropped(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	long := a.newConversation()
	small := a.newConversation()
	writeLongChat(t, long.sid, 24)
	writeLongChat(t, small.sid, 1)
	a.restoreSessions()
	var cl, cs *conversation
	for _, c := range a.convs.Peek() {
		switch c.sid {
		case long.sid:
			cl = c
		case small.sid:
			cs = c
		}
	}
	if cl == nil || cs == nil {
		t.Fatal("restored chats not found")
	}
	a.openConversationNow(cs)
	tt.Frame()
	if got := len(a.turns.Peek()); got != 2 {
		t.Fatalf("small chat shows %d turns, want 2", got)
	}
	// Cold-open the long chat and leave it before its read lands.
	a.openConversationNow(cl)
	a.openConversationNow(cs)
	tt.Frame()
	if a.cur != cs {
		t.Fatal("the window left the small chat")
	}
	// Pump frames until the long chat's background read lands.
	deadline := time.Now().Add(5 * time.Second)
	for cl.hydrating {
		if !time.Now().Before(deadline) {
			t.Fatal("the long chat's background read never landed")
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if got := len(a.turns.Peek()); got != 2 {
		t.Fatalf("the small chat on show shows %d turns after the long read landed, want 2", got)
	}
	if cl.store == nil || len(cl.turns) != 48 {
		t.Fatalf("the long chat kept store=%v turns=%d, want its read result", cl.store != nil, len(cl.turns))
	}
	if cl.lock != nil {
		t.Fatal("the long chat kept its lock while not on show")
	}
	// Switching back reuses the loaded store; no transcript read.
	firstStore := cl.store
	a.openConversationNow(cl)
	tt.Frame()
	if cl.store != firstStore {
		t.Fatal("switching back reread the long chat's transcript")
	}
	waitTurns(t, tt, a, 48)
}

// waitExplorer pumps frames until the explorer lists an entry by name.
func waitExplorer(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		for _, e := range a.entries.Peek() {
			if e.name == want {
				return
			}
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("explorer never listed %q (dir %q, note %q)", want, a.dirPath.Peek(), a.dirNote.Peek())
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
}

// slowReadDir replaces the explorer's directory reader: a path whose base
// matches slow gets held for the delay, and every call is counted so the
// test waits for in-flight scans before restoring the real reader.
func slowReadDir(t *testing.T, slow string, delay time.Duration) {
	t.Helper()
	orig := readDir
	var mu sync.Mutex
	inFlight := 0
	readDir = func(path string) ([]os.DirEntry, error) {
		mu.Lock()
		inFlight++
		mu.Unlock()
		if filepath.Base(path) == slow {
			time.Sleep(delay)
		}
		out, err := orig(path)
		mu.Lock()
		inFlight--
		mu.Unlock()
		return out, err
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(3 * time.Second)
		for {
			mu.Lock()
			n := inFlight
			mu.Unlock()
			if n == 0 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Errorf("an explorer scan was still in flight when the test ended")
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		readDir = orig
	})
}

// TestOpenChatDoesNotBlockOnSlowExplorerScan: following a chat into a
// project with a slow folder scan must not stall the switch or the frame
// that follows; the entries arrive later.
func TestOpenChatDoesNotBlockOnSlowExplorerScan(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	dirA, dirB := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(dirA, "alpha.txt"), "a")
	writeTestFile(t, filepath.Join(dirB, "beta.txt"), "b")
	pA := a.newProject("Alpha", dirA)
	pB := a.newProject("Beta", dirB)
	cA := a.newConversation()
	cA.proj = pA.id
	cB := a.newConversation()
	cB.proj = pB.id
	a.refreshChats()
	a.openConversationNow(cA)
	waitExplorer(t, tt, a, "alpha.txt")
	slowReadDir(t, filepath.Base(dirB), 200*time.Millisecond)

	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	start := time.Now()
	a.openConversationNow(cB)
	open := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if open > hard {
		t.Fatalf("opening a chat in a project with a slow folder scan took %v, want under %v (120Hz)", open, hard)
	}
	if frame > hard {
		t.Fatalf("frame after the switch took %v, want under %v (120Hz)", frame, hard)
	}
	waitExplorer(t, tt, a, "beta.txt")
	if got := a.dirPath.Peek(); got != dirB {
		t.Fatalf("explorer shows %q, want %q", got, dirB)
	}
	t.Logf("slow explorer scan: open %s, frame %s", open, frame)
}

// TestExplorerScanDropsStaleResult: a slow scan of one folder landing after
// a fast scan of another must not replace the folder on show.
func TestExplorerScanDropsStaleResult(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	dirSlow, dirFast := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(dirSlow, "slow.txt"), "s")
	writeTestFile(t, filepath.Join(dirFast, "fast.txt"), "f")
	slowReadDir(t, filepath.Base(dirSlow), 200*time.Millisecond)

	a.requestDir(dirSlow)
	a.requestDir(dirFast)
	waitExplorer(t, tt, a, "fast.txt")
	// Wait past the slow scan's landing, pumping frames so its post runs.
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if got := a.dirPath.Peek(); got != dirFast {
		t.Fatalf("explorer shows %q after the stale scan landed, want %q", got, dirFast)
	}
	for _, e := range a.entries.Peek() {
		if e.name == "slow.txt" {
			t.Fatalf("stale scan replaced the entries: %+v", a.entries.Peek())
		}
	}
	for _, e := range a.entries.Peek() {
		if e.name == "fast.txt" {
			return
		}
	}
	t.Fatalf("fast folder entries missing: %+v", a.entries.Peek())
}

// TestOpenChatWithDiffTabDoesNotBlockOnDiffRead: with the Diff tab on show,
// switching chats reads the chat's kept changes off the window's thread;
// the switch and the frame after it must fit one 120Hz refresh, and the
// list lands for the chat on show.
func TestOpenChatWithDiffTabDoesNotBlockOnDiffRead(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hello world\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{text: "wrote it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write one file")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	first := a.cur
	other := a.newConversation()
	other.proj = first.proj
	a.refreshChats()
	tt.Frame()

	// Show the Diff tab on the first chat and wait for its first read.
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	tt.Frame()
	deadline := time.Now().Add(3 * time.Second)
	for len(a.diffChanges.Peek()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if len(a.diffChanges.Peek()) == 0 {
		t.Fatal("the Diff tab never listed the first chat's change")
	}

	orig := diffChangesLoader
	defer func() { diffChangesLoader = orig }()
	var loads atomic.Int32
	diffChangesLoader = func(sid, root string) []diffChange {
		loads.Add(1)
		time.Sleep(300 * time.Millisecond)
		return orig(sid, root)
	}
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	start := time.Now()
	a.openConversationNow(other)
	open := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if open > hard {
		t.Fatalf("switching chats with the Diff tab on show took %v, want under %v (120Hz)", open, hard)
	}
	if frame > hard {
		t.Fatalf("frame after the switch took %v, want under %v (120Hz)", frame, hard)
	}
	waitDiff(t, tt, "the other chat's changes", func() bool {
		return loads.Load() == 1 && len(a.diffChanges.Peek()) == 0 && !a.diffStale
	})
	// Switching back shows the first chat's change again, still off-thread.
	start = time.Now()
	a.openConversationNow(first)
	open = time.Since(start)
	if open > hard {
		t.Fatalf("switching back with the Diff tab on show took %v, want under %v (120Hz)", open, hard)
	}
	waitDiff(t, tt, "the first chat's change after switching back", func() bool {
		list := a.diffChanges.Peek()
		return loads.Load() == 2 && len(list) == 1 && list[0].Name == "a.txt"
	})
	t.Logf("Diff tab switch: open %s, frame %s", open, frame)
}

// slowReadFile replaces the explorer's file reader: a file whose base name
// matches slow is held for the delay, and the test waits for in-flight
// reads before restoring the real reader.
func slowReadFile(t *testing.T, slow string, delay time.Duration) {
	t.Helper()
	orig := readFile
	var mu sync.Mutex
	inFlight := 0
	readFile = func(path string) ([]byte, error) {
		mu.Lock()
		inFlight++
		mu.Unlock()
		if filepath.Base(path) == slow {
			time.Sleep(delay)
		}
		out, err := orig(path)
		mu.Lock()
		inFlight--
		mu.Unlock()
		return out, err
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(3 * time.Second)
		for {
			mu.Lock()
			n := inFlight
			mu.Unlock()
			if n == 0 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Errorf("a file read was still in flight when the test ended")
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		readFile = orig
	})
}

// TestOpenFileDoesNotBlockOnSlowRead: opening a large file reads it in the
// background, so the click and the next frame stay inside one 120Hz
// refresh; a later open replaces an earlier one still reading, and the
// file lands in the editor.
func TestOpenFileDoesNotBlockOnSlowRead(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.panel.Set(true)
	tt.Frame()
	dir := t.TempDir()
	big := filepath.Join(dir, "big.txt")
	other := filepath.Join(dir, "other.txt")
	body := strings.Repeat("# heading\nsome line of text for the editor\n", 6000)
	writeTestFile(t, big, body)
	writeTestFile(t, other, body)
	slowReadFile(t, "big.txt", 300*time.Millisecond)

	waitDoc := func(want string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for a.docPath.Peek() != want {
			if !time.Now().Before(deadline) {
				t.Fatalf("the editor shows %q, want %q", a.docPath.Peek(), want)
			}
			tt.Frame()
			time.Sleep(time.Millisecond)
		}
	}
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	start := time.Now()
	a.openFile(big)
	open := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if open > hard {
		t.Fatalf("opening a large file took %v on the window's thread, want under %v (120Hz)", open, hard)
	}
	if frame > hard {
		t.Fatalf("frame after opening the file took %v, want under %v (120Hz)", frame, hard)
	}
	waitDoc(big)
	if a.panelTab.Peek() != tabDoc {
		t.Fatalf("panel tab = %d, want the editor", a.panelTab.Peek())
	}
	// A newer open wins: the slow big file landing later does not replace it.
	a.openFile(big)
	a.openFile(other)
	waitDoc(other)
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if got := a.docPath.Peek(); got != other {
		t.Fatalf("after the slow read landed the editor shows %q, want %q", got, other)
	}
	t.Logf("large file open: open %s, frame %s", open, frame)
}

// TestStartupFirstFrameBudget: with 30 restored chats the window's first
// frame lays out only its shell (the chat and project lists mount on the
// next frame), keeping the first frame's layout inside its startup budget;
// the lists are on show one frame later inside one startup refresh.
func TestStartupFirstFrameBudget(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	now := time.Now()
	for i := 0; i < 30; i++ {
		writeSearchSession(t, fmt.Sprintf("s-start-%02d", i), fmt.Sprintf("Chat %02d", i), false,
			now.Add(-time.Duration(i+1)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"hello"}]}`)
	}
	a.restoreSessions()
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	// The first frame (drawn by NewTester) holds the shell only: the chat
	// list has not mounted, and the layout stays small (546 measured / 94
	// shaped with the list in the first frame).
	if tt.HasText("Chat 29") {
		t.Fatal("the chat list mounted in the first frame; it should wait for the next frame")
	}
	first := tt.Stats()
	if first.Measured > 300 || first.Shaped > 48 {
		t.Fatalf("first frame laid out %d measured / %d shaped, want at most 300 / 48", first.Measured, first.Shaped)
	}
	start := time.Now()
	tt.Frame()
	second := time.Since(start)
	budget := 2 * frame120
	if raceEnabled {
		budget *= 10
	}
	if second > budget {
		t.Fatalf("second frame (mounting the chat list) took %v, want under %v", second, budget)
	}
	if !tt.HasText("Chat 29") {
		t.Fatalf("the chat list did not appear on the second frame: %q", tt.Texts())
	}
	t.Logf("startup: first frame %d measured / %d shaped, second frame %s",
		first.Measured, first.Shaped, second)
}

// TestChatSwitchPreviewFollowsOwnChat (TC120-17): switching chats brings
// each chat's own Preview tab page back and re-claims it for the chat on
// show, so a page's messages go to the chat that opened it; a quick switch
// leaves the last chat's own page, not the one before it.
func TestChatSwitchPreviewFollowsOwnChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	pageA := filepath.Join(dir, "a.html")
	pageB := filepath.Join(dir, "b.html")
	writeTestFile(t, pageA, "<p>a</p>")
	writeTestFile(t, pageB, "<p>b</p>")
	_, baseURL := newFakeModel(t)
	a, tt := projectApp(t, dir, baseURL)
	cA := a.cur
	a.previewPageFor(pageA, cA.id)
	tt.Frame()
	if got := a.previewAddr.Peek(); got != pageA {
		t.Fatalf("preview on the first chat = %q, want %q", got, pageA)
	}
	claimOf := func(id string) int {
		artifactReg.Lock()
		defer artifactReg.Unlock()
		return artifactReg.targets[id].convID
	}

	cB := a.newConversationIn(cA.proj)
	a.openConversationNow(cB)
	tt.Frame()
	if got := a.previewAddr.Peek(); got != "" {
		t.Fatalf("a chat without a preview shows %q", got)
	}
	a.previewPageFor(pageB, cB.id)
	tt.Frame()
	if got := a.previewID; got != artifactID(pageB) {
		t.Fatalf("preview id on the second chat = %q, want %q", got, artifactID(pageB))
	}
	if id := claimOf(artifactID(pageB)); id != cB.id {
		t.Fatalf("the second chat's page is claimed for chat %d, want %d", id, cB.id)
	}

	// Re-claim the first chat's page for the second chat, as if it had been
	// opened there: coming back must claim it for the first chat again.
	artifactClaim(artifactID(pageA), a, cB.id)
	// Switching back brings the first chat's own page and claim.
	a.openConversationNow(cA)
	tt.Frame()
	if got := a.previewAddr.Peek(); got != pageA {
		t.Fatalf("preview back on the first chat = %q, want %q", got, pageA)
	}
	if got := a.previewID; got != artifactID(pageA) {
		t.Fatalf("preview id back on the first chat = %q, want %q", got, artifactID(pageA))
	}
	if id := claimOf(artifactID(pageA)); id != cA.id {
		t.Fatalf("the first chat's page is claimed for chat %d, want %d", id, cA.id)
	}
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview {
		t.Fatalf("the panel left the preview tab: open=%v tab=%d", a.panel.Get(), a.panelTab.Peek())
	}
	// A quick switch away and back leaves the last chat's page on show.
	a.openConversationNow(cB)
	a.openConversationNow(cA)
	tt.Frame()
	if got := a.previewID; got != artifactID(pageA) {
		t.Fatalf("after a quick switch preview id = %q, want the first chat's %q", got, artifactID(pageA))
	}
	if id := claimOf(artifactID(pageA)); id != cA.id {
		t.Fatalf("after a quick switch the page is claimed for chat %d, want %d", id, cA.id)
	}
}

// waitDiffGitIdle waits until no background read is gathering git facts,
// so a test can replace the git call hooks without racing one.
func waitDiffGitIdle(t *testing.T, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.diffGitFacts.mu.Lock()
		n := len(a.diffGitFacts.busy)
		a.diffGitFacts.mu.Unlock()
		if n == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatal("a background git facts read never finished")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// resetDiffGitFacts drops the cached git facts so a test can observe the
// cold path: a chat's open prefetches the facts, so the menu is normally
// warm by the first click.
func resetDiffGitFacts(t *testing.T, a *app) {
	t.Helper()
	waitDiffGitIdle(t, a)
	a.diffGitFacts.mu.Lock()
	a.diffGitFacts.items = nil
	a.diffGitFacts.mu.Unlock()
}

// slowDiffGit replaces the git calls the Diff and worktree menus' facts come
// from: each call is held for delay, and restore waits for the background
// read to finish before putting the real functions back.
func slowDiffGit(t *testing.T, a *app, delay time.Duration) (restore func()) {
	t.Helper()
	waitDiffGitIdle(t, a)
	origTree, origBases := isGitWorkTree, worktreeBases
	var mu sync.Mutex
	inFlight := 0
	isGitWorkTree = func(dir string) bool {
		mu.Lock()
		inFlight++
		mu.Unlock()
		defer func() {
			mu.Lock()
			inFlight--
			mu.Unlock()
		}()
		time.Sleep(delay)
		return origTree(dir)
	}
	worktreeBases = func(root string) []string {
		mu.Lock()
		inFlight++
		mu.Unlock()
		defer func() {
			mu.Lock()
			inFlight--
			mu.Unlock()
		}()
		time.Sleep(delay)
		return origBases(root)
	}
	return func() {
		deadline := time.Now().Add(5 * time.Second)
		for {
			mu.Lock()
			n := inFlight
			mu.Unlock()
			if n == 0 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Errorf("a slow git call was still in flight at the end of the test")
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		isGitWorkTree, worktreeBases = origTree, origBases
	}
}

// slowGitDiffLoader holds a git diff read open, so a test can tell whether
// the click that started it waited for it.
func slowGitDiffLoader(t *testing.T, delay time.Duration) (restore func()) {
	t.Helper()
	orig := loadGitDiffChanges
	var mu sync.Mutex
	inFlight := 0
	loadGitDiffChanges = func(root string, sel gitDiffSelection, base string) ([]diffChange, error) {
		mu.Lock()
		inFlight++
		mu.Unlock()
		defer func() {
			mu.Lock()
			inFlight--
			mu.Unlock()
		}()
		time.Sleep(delay)
		return orig(root, sel, base)
	}
	return func() {
		deadline := time.Now().Add(5 * time.Second)
		for {
			mu.Lock()
			n := inFlight
			mu.Unlock()
			if n == 0 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Errorf("a slow git diff read was still in flight at the end of the test")
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		loadGitDiffChanges = orig
	}
}

// diffFactsReady reports whether a folder's git facts are cached and no
// background read is still gathering them.
func diffFactsReady(a *app, folder string) bool {
	if _, ok := a.cachedDiffGitFacts(folder); !ok {
		return false
	}
	a.diffGitFacts.mu.Lock()
	defer a.diffGitFacts.mu.Unlock()
	return !a.diffGitFacts.busy[folder]
}

// TestDiffSourceMenuDoesNotBlockOnGit: opening the Diff tab's source menu
// never starts git on the window's thread. With no facts cached yet the
// menu opens at once with the chat's own source and a checking note, and
// the git facts land in the background for the next open.
func TestDiffSourceMenuDoesNotBlockOnGit(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(project, "mod.txt"), "one\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(project, "mod.txt"), "two\n")
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, project, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	tt.Frame()
	folder, _ := a.diffGitFolderNow()
	resetDiffGitFacts(t, a)
	if _, ok := a.cachedDiffGitFacts(folder); ok {
		t.Fatal("the test needs an empty git facts cache")
	}
	restore := slowDiffGit(t, a, 300*time.Millisecond)
	defer restore()

	start := time.Now()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("open the source menu: %v", err)
	}
	open := time.Since(start)
	tt.Frame()
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	if open > hard {
		t.Fatalf("opening the Diff source menu took %v with git slow, want under %v (120Hz)", open, hard)
	}
	if !tt.HasText(tr("Checking git…", "正在检查 git…")) {
		t.Fatalf("the menu while git facts are pending = %q", tt.Texts())
	}
	deadline := time.Now().Add(5 * time.Second)
	for !diffFactsReady(a, folder) {
		if !time.Now().Before(deadline) {
			t.Fatal("the background git facts never landed")
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	restore()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("reopen the source menu: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		tr("Unstaged", "未暂存"), tr("Staged", "已暂存"),
		tr("Against HEAD", "对 HEAD"), tr("Against branch…", "对分支…"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the source menu lacks %q once the facts landed: %q", want, tt.Texts())
		}
	}
}

// TestDiffSourceMenuUsesCachedGitFacts: the source menu lists the git
// sources from the facts the background read cached; it does not ask git
// again when it opens, so the repository disappearing on disk does not hide
// the entries until the facts are refreshed.
func TestDiffSourceMenuUsesCachedGitFacts(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, project, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := os.RemoveAll(filepath.Join(project, ".git")); err != nil {
		t.Fatalf("remove .git: %v", err)
	}
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("open the source menu: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		tr("Unstaged", "未暂存"), tr("Staged", "已暂存"),
		tr("Against HEAD", "对 HEAD"), tr("Against branch…", "对分支…"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the source menu lacks %q from its cached facts: %q", want, tt.Texts())
		}
	}
}

// TestSetDiffSourceDoesNotBlockOnGit: picking a git source in the menu
// reads the diff off the window's thread; the click and the frame after it
// fit one 120Hz refresh while the git diff is held open, and the changes
// land later.
func TestSetDiffSourceDoesNotBlockOnGit(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(project, "mod.txt"), "one\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(project, "mod.txt"), "two\n")
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, project, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("open the source menu: %v", err)
	}
	tt.Frame()
	restore := slowGitDiffLoader(t, 300*time.Millisecond)
	defer restore()
	start := time.Now()
	if err := tt.Click(tr("Unstaged", "未暂存")); err != nil {
		t.Fatalf("click Unstaged: %v", err)
	}
	picked := time.Since(start)
	tt.Frame()
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	if picked > hard {
		t.Fatalf("picking a git Diff source took %v with git slow, want under %v (120Hz)", picked, hard)
	}
	if got := a.diffGitSig().Peek().src; got != srcUnstaged {
		t.Fatalf("source = %v, want unstaged", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		found := false
		for _, c := range a.diffChanges.Peek() {
			if c.Name == "mod.txt" {
				found = true
			}
		}
		if found {
			break
		}
		if !time.Now().Before(deadline) {
			tt.Frame()
			t.Fatalf("the unstaged changes never landed: %+v (note %q)", a.diffChanges.Peek(), a.diffNoteSig().Peek())
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	restore()
	if note := a.diffNoteSig().Peek(); note != "" {
		t.Fatalf("note = %q, want none", note)
	}
	t.Logf("git source pick: click %s", picked)
}

// TestWorktreeMenuDoesNotBlockOnGit: opening the composer's worktree picker
// never starts git on the window's thread. With no facts cached yet the
// menu opens at once with the local workspace and a checking note, and the
// git facts land in the background for the next open, which lists the new
// worktree entry with the branches.
func TestWorktreeMenuDoesNotBlockOnGit(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	runTestGit(t, project, "branch", "feat-a")
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "demo", Path: project, Trusted: &yes}},
	}
	a := newTestApp(t, cfg)
	a.projID.Set(1)
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	t.Cleanup(a.releaseSessionLocks)
	tt.Frame()
	folder, _ := a.diffGitFolderNow()
	resetDiffGitFacts(t, a)
	restore := slowDiffGit(t, a, 300*time.Millisecond)
	defer restore()

	start := time.Now()
	if err := tt.Click(tr("Local", "本地")); err != nil {
		t.Fatalf("open the worktree picker: %v", err)
	}
	open := time.Since(start)
	tt.Frame()
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	if open > hard {
		t.Fatalf("opening the worktree menu took %v with git slow, want under %v (120Hz)", open, hard)
	}
	if !tt.HasText(tr("Checking git…", "正在检查 git…")) {
		t.Fatalf("the worktree menu while git facts are pending = %q", tt.Texts())
	}
	deadline := time.Now().Add(5 * time.Second)
	for !diffFactsReady(a, folder) {
		if !time.Now().Before(deadline) {
			t.Fatal("the background git facts never landed")
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	restore()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(tr("Local", "本地")); err != nil {
		t.Fatalf("reopen the worktree picker: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("New worktree…", "新建工作树…")) {
		t.Fatalf("the worktree menu lacks the new worktree entry once facts landed: %q", tt.Texts())
	}
	if tt.HasText(tr("Checking git…", "正在检查 git…")) {
		t.Fatalf("the worktree menu still says checking git: %q", tt.Texts())
	}
}

// TestSwitchingChatsDoesNotBlockOnAStalledTurn is the runtime UI-thread
// watchdog for the switch path: while one chat's model call is held open by
// the server, opening another chat and drawing a frame must return at once.
// A synchronous model call, or a wait on the running chat's lock, on the
// window thread fails here.
func TestSwitchingChatsDoesNotBlockOnAStalledTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	defer releaseGate()
	fm, baseURL := newFakeModel(t, modelTurn{text: "answer", gate: gate})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	first := a.cur
	other := a.newConversation()
	tt.Frame()
	sendPrompt(t, tt, "work")
	deadline := time.Now().Add(3 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the stalled turn never reached the model")
	}
	done := make(chan struct{})
	go func() {
		a.openConversationNow(other)
		tt.Frame()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		releaseGate()
		<-done
		t.Fatal("switching chats blocked the window while another chat's model call was pending")
	}
	if a.cur != other || a.active.Peek() != other.id {
		t.Fatal("the switch did not put the other chat on show")
	}
	releaseGate()
	a.openConversationNow(first)
	tt.Frame()
	waitTurnDone(t, tt, a, 2)
}
