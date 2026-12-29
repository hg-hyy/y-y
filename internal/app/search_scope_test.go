package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// TestSearchNeverMatchesReasoning checks that reasoning is out of search:
// reasoning streamed by the model (kept in thinking.json and the transcript)
// matches nothing, while the reply's text still does.
func TestSearchNeverMatchesReasoning(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{reasoning: "zebra reasoning secret", text: "visible answer"})
	a, tt := projectApp(t, t.TempDir(), baseURL)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)

	if hits, _, err := a.searchChats("zebra", searchOptions{}); err != nil || len(hits) != 0 {
		t.Fatalf("search for the reasoning = %+v err %v, want no match", hits, err)
	}
	if hits, _, err := a.searchChats("secret", searchOptions{}); err != nil || len(hits) != 0 {
		t.Fatalf("search for the reasoning = %+v err %v, want no match", hits, err)
	}
	if hits, _, err := a.searchChats("visible answer", searchOptions{}); err != nil || len(hits) != 1 || hits[0].turn != 1 {
		t.Fatalf("search for the reply = %+v err %v, want the reply at turn 1", hits, err)
	}
}

// TestSearchSkipsExpandedFileBlocks checks that the file contents an @mention
// expands into the prompt are context for the model only: search matches what
// the person typed, not the attached file's body, and the rebuilt chat shows
// the mention as typed.
func TestSearchSkipsExpandedFileBlocks(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "guide.md"), []byte("zebra secret file body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "summarized"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("@gu")
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Type("summarize this")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)

	if hits, _, err := a.searchChats("zebra", searchOptions{}); err != nil || len(hits) != 0 {
		t.Fatalf("search for the attached file's body = %+v err %v, want no match", hits, err)
	}
	hits, _, err := a.searchChats("summarize this", searchOptions{})
	if err != nil {
		t.Fatalf("search for the question: %v", err)
	}
	// The auto title is the typed question, so a title hit is fine; the
	// message hit must be the typed prompt at turn 1.
	msg := hits[:0]
	for _, h := range hits {
		if !h.titleHit {
			msg = append(msg, h)
		}
	}
	if len(msg) != 1 || msg[0].turn != 1 {
		t.Fatalf("search for the question = %+v err %v, want one message hit at turn 1", hits, err)
	}
	// The rebuilt chat shows the mention as typed, not the expanded block.
	if a.cur == nil {
		t.Fatal("no chat on show")
	}
	rebuilt := a.turnsFromStore(a.cur, a.cur.store)
	if len(rebuilt) < 2 || rebuilt[0].text.Peek() != "@docs/guide.md summarize this" {
		if len(rebuilt) < 2 {
			t.Fatalf("rebuilt turns = %d, want the question and the reply", len(rebuilt))
		}
		t.Fatalf("rebuilt question = %q, want the mention as typed", rebuilt[0].text.Peek())
	}
	if strings.Contains(rebuilt[0].text.Peek(), "zebra") {
		t.Fatalf("rebuilt question carries the expanded file: %q", rebuilt[0].text.Peek())
	}
}

// TestSearchSkipsAttachmentBody checks that a file sent as a pill alone (no
// typed text) is still a turn in the window, but its contents match no search.
func TestSearchSkipsAttachmentBody(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "got it"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("# notes\nsecret-token-42\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !a.addFileAttachment(path) {
		t.Fatalf("addFileAttachment(%q) failed", path)
	}
	tt.Frame()
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	waitTurnDone(t, tt, a, 2)

	if hits, _, err := a.searchChats("secret-token-42", searchOptions{}); err != nil || len(hits) != 0 {
		t.Fatalf("search for the attachment's body = %+v err %v, want no match", hits, err)
	}
	// The chat's title is the attachment's name, so a title hit is fine; the
	// message text itself matches nothing.
	if hits, _, err := a.searchChats("notes.md", searchOptions{}); err != nil {
		t.Fatalf("search for the attachment's name: %v", err)
	} else {
		for _, h := range hits {
			if !h.titleHit {
				t.Fatalf("search for the attachment's name = %+v err %v, want no message hit", hits, err)
			}
		}
	}
	rebuilt := a.turnsFromStore(a.cur, a.cur.store)
	if len(rebuilt) < 2 {
		t.Fatalf("rebuilt turns = %d, want the attachment turn and the reply", len(rebuilt))
	}
	if got := rebuilt[0].text.Peek(); got != "" {
		t.Fatalf("rebuilt attachment turn = %q, want empty (the pill is shown)", got)
	}
}

// TestSearchIgnoresFailedWritesAndReads checks that a plain search (no tool
// flag) does not match a failed write's path or a read's path, while the
// reply's text still matches.
func TestSearchIgnoresFailedWritesAndReads(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-art", "Art chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"look"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"functionCall","callID":"c1","name":"write_file","arguments":"{\"path\":\"zebra-failed.md\",\"content\":\"x\"}"}]},`+
			`{"role":"tool","contents":[{"type":"functionResult","callID":"c1","result":"Error: denied"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"functionCall","callID":"c2","name":"read_file","arguments":"{\"path\":\"zebra-read.md\"}"}]},`+
			`{"role":"tool","contents":[{"type":"functionResult","callID":"c2","result":"read ok"}]},`+
			`{"role":"assistant","id":"3","contents":[{"type":"text","text":"all done"}]}`)
	a, _ := searchWindow(t)
	if hits, _, err := a.searchChats("zebra", searchOptions{}); err != nil || len(hits) != 0 {
		t.Fatalf("search for failed or read paths = %+v err %v, want no match", hits, err)
	}
	if hits, _, err := a.searchChats("all done", searchOptions{}); err != nil || len(hits) != 1 {
		t.Fatalf("search for the reply = %+v err %v, want the text hit", hits, err)
	}
}

// TestSearchFindsInterruptedTurnNumber checks a chat whose store turn count
// is smaller than its shown prompts (stopped turns never counted): search and
// the window agree on the turn numbers, so opening a hit in the last turn
// jumps to it instead of saying it left the window, and the rating and
// reasoning of the completed turn still come back under its store key.
func TestSearchFindsInterruptedTurnNumber(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	dir := sessionDirOf(t, "s-stop")
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	user := func(text string) *message.Message {
		m := message.NewText(text)
		m.Role = message.RoleUser
		return m
	}
	assistant := func(text string) *message.Message {
		m := message.NewText(text)
		m.Role = message.RoleAssistant
		return m
	}
	items := []*message.Message{
		user("first question"),
		assistant("first answer"),
		user("[harness] turn 1 | context 1 tokens"),
		user("second question stopped"),
		assistant("partial second"),
		user("[harness] stopped by the user"),
		user("third question stopped"),
		assistant("partial third"),
		user("fourth question"),
		assistant("the zebra answer"),
		user("[harness] turn 2 | context 2 tokens"),
	}
	if err := st.ReplaceItems(items); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{
		Title: "Stopped chat", Turn: 2, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	st.SaveThinking(2, "thinking of store turn 2")
	st.SaveFeedback(2, "up")

	a, tt := searchWindow(t)
	if a.cur == nil || a.cur.sid != "s-stop" {
		t.Fatalf("the restored chat is not on show: %v", a.cur)
	}
	turns := a.turns.Peek()
	var q4, r4 *turn
	for _, tr := range turns {
		if tr.mine && tr.text.Peek() == "fourth question" {
			q4 = tr
		}
		if !tr.mine && tr.text.Peek() == "the zebra answer" {
			r4 = tr
		}
	}
	if q4 == nil || r4 == nil {
		t.Fatalf("rebuilt turns lack the fourth question or its reply: %d turns", len(turns))
	}
	if q4.num != 4 || r4.num != 4 {
		t.Fatalf("turn numbers = question %d reply %d, want 4 and 4", q4.num, r4.num)
	}
	if r4.storeKey != 2 {
		t.Fatalf("reply store key = %d, want 2", r4.storeKey)
	}
	if got := r4.think.Peek(); got != "thinking of store turn 2" {
		t.Fatalf("reply reasoning = %q, want the reasoning saved under store turn 2", got)
	}
	if got := replyFeedback(r4); got != "up" {
		t.Fatalf("reply rating = %q, want up from store turn 2", got)
	}
	// The stopped turns borrow no store key: the next completed turn's
	// rating and reasoning are not shown under them.
	for _, tr := range turns {
		if !tr.mine && (tr.text.Peek() == "partial second" || tr.text.Peek() == "partial third") {
			if tr.storeKey != 0 || tr.think.Peek() != "" || replyFeedback(tr) != "" {
				t.Fatalf("stopped reply %q = key %d think %q rating %q, want none", tr.text.Peek(), tr.storeKey, tr.think.Peek(), replyFeedback(tr))
			}
		}
	}

	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 1 || hits[0].turn != 4 {
		t.Fatalf("search = %+v err %v, want the zebra reply at turn 4", hits, err)
	}
	if hits, _, err := a.searchChats("second question stopped", searchOptions{}); err != nil || len(hits) != 1 || hits[0].turn != 2 {
		t.Fatalf("search for the stopped question = %+v err %v, want turn 2", hits, err)
	}
	if got := turnByNumber(turns, 2); got == nil {
		t.Fatal("turnByNumber(2) is nil, want the stopped question")
	}

	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if !tt.HasText(searchHitLine(hits[0])) {
		t.Fatalf("the panel does not show the hit: %v", tt.Texts())
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.searchUI().open.Peek() {
		t.Fatal("Enter left the search panel open")
	}
	if reply := lastReplyText(a); strings.Contains(reply, "no longer in the current window") {
		t.Fatalf("opening the turn 4 hit said it left the window: %q", reply)
	}
	if a.pinned {
		t.Fatal("Enter on the turn 4 hit did not jump to it")
	}
}

// TestSearchFindsArtifactNames checks that a file a reply wrote or edited is
// findable by its name, as a hit of the turn that made it, and that opening
// the hit jumps to that turn instead of claiming it left the window.
func TestSearchFindsArtifactNames(t *testing.T) {
	dir := t.TempDir()
	write, _ := json.Marshal(map[string]string{"path": "report-zebra.md", "content": "hello\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(write)}},
		modelTurn{text: "wrote the report"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write the report")
	waitTurnDone(t, tt, a, 2)

	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 1 {
		t.Fatalf("search = %+v err %v, want one artifact hit", hits, err)
	}
	h := hits[0]
	if !h.artifact || !h.reply || h.turn != 1 || h.titleHit {
		t.Fatalf("hit = %+v, want an artifact hit of the reply at turn 1", h)
	}
	line := searchHitLine(h)
	if !strings.Contains(line, "turn 1") || !strings.Contains(line, "artifact") || !strings.Contains(line, "report-zebra.md") {
		t.Fatalf("hit line = %q, want turn, artifact and the file name", line)
	}
	if meta := sidebarHitMeta(h); !strings.Contains(meta, "turn 1") || !strings.Contains(meta, "artifact") {
		t.Fatalf("sidebar meta = %q, want turn and artifact", meta)
	}
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if !tt.HasText(line) {
		t.Fatalf("the panel does not show the artifact hit: %v", tt.Texts())
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.searchUI().open.Peek() {
		t.Fatal("Enter left the search panel open")
	}
	if a.pinned {
		t.Fatal("Enter on the artifact hit did not jump to the turn")
	}
	if reply := lastReplyText(a); strings.Contains(reply, "no longer in the current window") {
		t.Fatalf("opening the artifact hit said it left the window: %q", reply)
	}
}
