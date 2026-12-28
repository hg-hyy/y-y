package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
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
