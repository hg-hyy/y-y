package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

const summaryEditOldBody = "## Goal\nKeep the original goal.\n\n## Constraints\n- stay offline\n\n## Hard Facts\n- port: 8080\n\n## Progress\n- built the first pass\n\n## Files\n- main.go\n\n## Open Questions\n- none\n\n## Next Steps\n- ship"

const summaryEditNewBody = "## Goal\nEdited goal: ship the summary editor.\n\n## Constraints\n- stay offline\n- keep the archive pointer\n\n## Hard Facts\n- port: 8080\n\n## Progress\n- summary edited by hand\n\n## Files\n- internal/app/summaryedit.go\n\n## Open Questions\n- none\n\n## Next Steps\n- run the gates"

const summaryEditOtherBody = "## Goal\nChanged elsewhere.\n\n## Constraints\n- none\n\n## Hard Facts\n- none\n\n## Progress\n- none\n\n## Files\n- none\n\n## Open Questions\n- none\n\n## Next Steps\n- none"

const summaryEditArchive = "<compaction_archives>\nOlder messages removed from this chat are archived at:\n- C:/tmp/archive.md\n</compaction_archives>"

// summaryEditText is a summary message's raw text: the marker, the body and
// the archive pointer compaction adds.
func summaryEditText(body string) string {
	return "[Summary]\n" + body + "\n\n" + summaryEditArchive
}

// appWithSummary opens a chat whose transcript holds a compaction summary with
// an archive pointer, a context message and one exchange.
func appWithSummary(t *testing.T) (*app, *ui.Tester, *transcript.Store, string) {
	t.Helper()
	isolateHome(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Model = "unknown-model" })
	ctx := a.contextBlock(a.cur)
	st, err := transcript.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldText := summaryEditText(summaryEditOldBody)
	summary := message.NewText(oldText)
	summary.Role = message.RoleAssistant
	st.ReplaceItems([]*message.Message{
		summary,
		message.NewText(ctx + "first question"),
		message.NewText("first answer"),
	})
	st.SetMeta(func(m *transcript.Meta) {
		m.Turn = 2
		m.LastContextTokens = 50000
	})
	a.cur.store = st
	a.bumpContext()
	tt.Frame()
	return a, tt, st, oldText
}

// TestCompactSummaryEditable edits the compaction summary from the Messages
// drill-down: the editor shows the body without the archive pointer, Save
// writes the edited summary back in place through ReplaceItems with the
// pointer kept, the meter is refreshed, a notice is added, and reopening the
// chat from disk keeps the edit.
func TestCompactSummaryEditable(t *testing.T) {
	a, tt, st, _ := appWithSummary(t)
	openContextDetail(t, tt, "Messages")
	if err := tt.Click("Edit summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	se := a.summaryEditUI()
	if !se.open.Peek() {
		t.Fatal("Edit summary did not open the editor")
	}
	if a.ctxOpen.Peek() {
		t.Fatal("the context panel stayed open behind the editor")
	}
	if got := se.text.Peek(); got != summaryEditOldBody {
		t.Fatalf("editor body = %q, want the summary body", got)
	}
	if strings.Contains(se.text.Peek(), "<compaction_archives>") {
		t.Fatal("the editor shows the archive pointer, which stays out of sight")
	}
	for _, want := range []string{"Edit compaction summary", "Save summary", "Cancel"} {
		if !tt.HasText(want) {
			t.Fatalf("the editor dialog lacks %q: %q", want, tt.Texts())
		}
	}

	se.text.Set(summaryEditNewBody)
	tt.Frame()
	if err := tt.Click("Save summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if se.open.Peek() {
		t.Fatal("Save summary left the editor open")
	}
	items := st.ItemsCopy()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	first := items[0].String()
	if !strings.HasPrefix(first, "[Summary]\n"+summaryEditNewBody) {
		t.Fatalf("first message = %q, want the edited summary", first)
	}
	if strings.Count(first, "<compaction_archives>") != 1 || !strings.Contains(first, "archive.md") {
		t.Fatalf("the edited summary lost or duplicated its archive pointer: %q", first)
	}
	if items[0].Role != message.RoleAssistant {
		t.Fatalf("summary role = %v, want assistant", items[0].Role)
	}
	if got := st.MetaCopy().LastContextTokens; got == 50000 {
		t.Fatalf("LastContextTokens stayed %d after the edit", got)
	}
	turns := a.turns.Peek()
	if len(turns) < 2 || !strings.Contains(turns[len(turns)-1].text.Peek(), "Compaction summary saved") {
		t.Fatalf("no save notice in the chat: %d turns", len(turns))
	}

	// Reopening the chat from disk keeps the edited summary and its pointer.
	st2, err := transcript.Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	saved := st2.ItemsCopy()
	if len(saved) != 3 || !strings.Contains(saved[0].String(), "Edited goal: ship the summary editor.") {
		t.Fatalf("reopened transcript = %q", saved[0].String())
	}
	if !strings.Contains(saved[0].String(), "<compaction_archives>") {
		t.Fatalf("reopened transcript lost the archive pointer: %q", saved[0].String())
	}

	// The drill-down shows the edited summary after the panel opens again.
	openContextDetail(t, tt, "Messages")
	if !tt.HasText("Edited goal: ship the summary editor.") {
		t.Fatalf("the Messages drill-down shows the old summary: %q", tt.Texts())
	}
}

// TestCompactSummaryEditRejectedWhileBusy keeps the editor shut while a run is
// in flight, refuses a save when a run starts while the editor is open, and
// saves the same edit once the run ends.
func TestCompactSummaryEditRejectedWhileBusy(t *testing.T) {
	a, tt, st, oldText := appWithSummary(t)
	a.busy.Set(true)
	tt.Frame()
	a.openSummaryEdit()
	tt.Frame()
	if a.summaryEditUI().open.Peek() {
		t.Fatal("openSummaryEdit opened the editor while a run is in flight")
	}
	a.busy.Set(false)
	tt.Frame()

	openContextDetail(t, tt, "Messages")
	if err := tt.Click("Edit summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	se := a.summaryEditUI()
	if !se.open.Peek() {
		t.Fatal("Edit summary did not open the editor")
	}
	se.text.Set(summaryEditNewBody)
	a.busy.Set(true)
	tt.Frame()
	if !tt.HasText("saving is disabled until it finishes") {
		t.Fatalf("the editor does not say saving is disabled: %q", tt.Texts())
	}
	a.saveSummaryEdit()
	tt.Frame()
	if !se.open.Peek() {
		t.Fatal("a save refused while busy closed the editor")
	}
	if !strings.Contains(se.err.Peek(), "run is in flight") {
		t.Fatalf("busy save error = %q, want the run-in-flight reason", se.err.Peek())
	}
	if got := st.ItemsCopy()[0].String(); got != oldText {
		t.Fatalf("a save while busy changed the transcript: %q", got)
	}
	_ = tt.Click("Save summary")
	tt.Frame()
	if got := st.ItemsCopy()[0].String(); got != oldText {
		t.Fatalf("a click on the disabled Save changed the transcript: %q", got)
	}

	a.busy.Set(false)
	tt.Frame()
	if err := tt.Click("Save summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if se.open.Peek() {
		t.Fatal("Save summary left the editor open after the run ended")
	}
	if got := st.ItemsCopy()[0].String(); !strings.HasPrefix(got, "[Summary]\n"+summaryEditNewBody) {
		t.Fatalf("first message after the run = %q, want the edited summary", got)
	}
}

// TestCompactSummaryEditValidates refuses an empty body, one over the length
// cap, one missing headings, and one whose summary changed since the editor
// opened, each time naming the reason and leaving the transcript untouched.
func TestCompactSummaryEditValidates(t *testing.T) {
	a, tt, st, oldText := appWithSummary(t)
	openContextDetail(t, tt, "Messages")
	if err := tt.Click("Edit summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	se := a.summaryEditUI()
	cases := []struct {
		name string
		body string
		want string
	}{
		{"empty", "  \n\t ", "cannot be empty"},
		{"too long", "## Goal\n" + strings.Repeat("x", summaryEditMaxRunes), "too long"},
		{"missing sections", "## Goal\nOnly the goal.", "missing sections"},
	}
	for _, tc := range cases {
		se.text.Set(tc.body)
		tt.Frame()
		if err := tt.Click("Save summary"); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		tt.Frame()
		if !se.open.Peek() {
			t.Fatalf("%s: a rejected save closed the editor", tc.name)
		}
		if got := se.err.Peek(); !strings.Contains(got, tc.want) {
			t.Fatalf("%s: error = %q, want %q", tc.name, got, tc.want)
		}
		if got := st.ItemsCopy()[0].String(); got != oldText {
			t.Fatalf("%s: a rejected save changed the transcript: %q", tc.name, got)
		}
	}
	se.text.Set("## Goal\nOnly the goal.")
	a.saveSummaryEdit()
	tt.Frame()
	for _, sec := range []string{"Constraints", "Hard Facts", "Next Steps"} {
		if !strings.Contains(se.err.Peek(), sec) {
			t.Fatalf("the missing-sections error = %q, want %s named", se.err.Peek(), sec)
		}
	}

	// A summary changed since the editor opened is not overwritten.
	se.text.Set(summaryEditNewBody)
	changed := message.NewText(summaryEditText(summaryEditOtherBody))
	changed.Role = message.RoleAssistant
	items := st.ItemsCopy()
	items[0] = changed
	st.ReplaceItems(items)
	a.saveSummaryEdit()
	tt.Frame()
	if !se.open.Peek() || !strings.Contains(se.err.Peek(), "changed since you opened it") {
		t.Fatalf("stale save: open=%v err=%q", se.open.Peek(), se.err.Peek())
	}
	if got := st.ItemsCopy()[0].String(); got != changed.String() {
		t.Fatalf("a stale save overwrote the summary: %q", got)
	}
	a.cancelSummaryEdit()

	// The parser: the archive block is split out, a collapse note after it
	// stays in the body, and saving never duplicates the pointer.
	body, archive := summaryEditParts(summaryEditText(summaryEditOldBody))
	if body != summaryEditOldBody || !strings.HasPrefix(archive, "<compaction_archives>") ||
		!strings.HasSuffix(archive, "</compaction_archives>") {
		t.Fatalf("summaryEditParts = %q, %q", body, archive)
	}
	noted := summaryEditText(summaryEditOldBody) + "\n\n(older history dropped without a summary: turn 2, 3 messages)"
	body, archive = summaryEditParts(noted)
	if !strings.Contains(body, "older history dropped") || !strings.HasPrefix(archive, "<compaction_archives>") {
		t.Fatalf("summaryEditParts with a collapse note = %q, %q", body, archive)
	}
	m := message.NewText(noted)
	m.Role = message.RoleAssistant
	if got := strings.Count(summaryEditMessage(m, body, archive).String(), "<compaction_archives>"); got != 1 {
		t.Fatalf("summaryEditMessage kept %d archive pointers, want 1", got)
	}
	if got := validateSummaryEdit(summaryEditNewBody); got != "" {
		t.Fatalf("validateSummaryEdit rejected a valid summary: %q", got)
	}
}

// TestCompactSummaryEditCancel closes the editor without writing: the
// transcript keeps the saved summary, no notice is added, and reopening shows
// the saved body rather than the cancelled edit.
func TestCompactSummaryEditCancel(t *testing.T) {
	a, tt, st, oldText := appWithSummary(t)
	turnsBefore := len(a.turns.Peek())
	openContextDetail(t, tt, "Messages")
	if err := tt.Click("Edit summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	se := a.summaryEditUI()
	if !se.open.Peek() {
		t.Fatal("Edit summary did not open the editor")
	}
	se.text.Set(summaryEditNewBody)
	tt.Frame()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if se.open.Peek() {
		t.Fatal("Cancel left the editor open")
	}
	if got := st.ItemsCopy()[0].String(); got != oldText {
		t.Fatalf("Cancel changed the transcript: %q", got)
	}
	if len(a.turns.Peek()) != turnsBefore {
		t.Fatalf("Cancel added chat turns: %d -> %d", turnsBefore, len(a.turns.Peek()))
	}
	a.openSummaryEdit()
	tt.Frame()
	if got := se.text.Peek(); got != summaryEditOldBody {
		t.Fatalf("reopened editor body = %q, want the saved summary", got)
	}
	if strings.Contains(se.text.Peek(), "Edited goal") {
		t.Fatal("the cancelled edit came back on reopening")
	}
	a.cancelSummaryEdit()
}
