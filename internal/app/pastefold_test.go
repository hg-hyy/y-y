package app

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// longPaste is a text over pasteFoldChars runes, starting with prefix.
func longPaste(prefix string) string {
	line := "alpha beta gamma delta epsilon zeta\n"
	return prefix + strings.Repeat(line, pasteFoldChars/len(line)+4)
}

// pasteInto pastes text into the focused composer through the clipboard.
func pasteInto(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard(text)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
}

// TestPasteFoldsLongText checks a short paste goes into the field as usual
// while a long one is folded into a pill that names its character count.
func TestPasteFoldsLongText(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	pasteInto(t, tt, "short text")
	if got := a.draft.Peek(); got != "short text" {
		t.Fatalf("short paste draft = %q", got)
	}
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("short paste made %d attachments", len(a.atts.Peek()))
	}

	a.replaceDraft("")
	tt.Frame()
	long := longPaste("")
	n := utf8.RuneCountInString(long)
	if n <= pasteFoldChars {
		t.Fatalf("test paste has %d runes, want more than %d", n, pasteFoldChars)
	}
	pasteInto(t, tt, long)
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("long paste filled the draft: %d runes", utf8.RuneCountInString(got))
	}
	list := a.atts.Peek()
	if len(list) != 1 || !list[0].isText() || list[0].text != long {
		t.Fatalf("long paste attachments = %d, want one folded text", len(list))
	}
	want := tr(fmt.Sprintf("Pasted text · %d characters", n), fmt.Sprintf("已粘贴长文本 · %d 字", n))
	if !tt.HasText(want) {
		t.Fatalf("folded pill text %q not shown: %q", want, tt.Texts())
	}
}

// TestFoldedPasteExpandsAndRemoves checks the pill's expand button puts the
// text into the field to edit and its remove button drops it.
func TestFoldedPasteExpandsAndRemoves(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	long := longPaste("")

	pasteInto(t, tt, long)
	if err := tt.Click(tr("Expand pasted text", "展开粘贴的长文本")); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("attachments after expand = %d, want 0", len(a.atts.Peek()))
	}
	if got := a.draft.Peek(); got != long {
		t.Fatalf("expanded draft has %d runes, want %d", utf8.RuneCountInString(got), utf8.RuneCountInString(long))
	}

	a.replaceDraft("")
	tt.Frame()
	pasteInto(t, tt, long)
	if err := tt.Click(tr("Remove pasted text", "移除粘贴的长文本")); err != nil {
		t.Fatalf("click remove: %v", err)
	}
	tt.Frame()
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("attachments after remove = %d, want 0", len(a.atts.Peek()))
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("removing the folded paste changed the draft: %q", got)
	}
}

// TestFoldedPasteSentWithMessage checks a folded paste goes out with the
// message as one text, after the typed text, and that a folded paste
// starting with "/" is sent as text rather than run as a command.
func TestFoldedPasteSentWithMessage(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "got it"}, modelTurn{text: "done too"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Summarize this:")
	tt.Frame()
	long := longPaste("")
	pasteInto(t, tt, long)
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)
	want := "Summarize this:\n\n" + long
	if got := a.turns.Peek()[0].text.Peek(); got != want {
		t.Fatalf("user turn text has %d runes, want the typed text then the paste", utf8.RuneCountInString(got))
	}
	if users := userTextsOf(fm.bodyAt(0)); len(users) == 0 || !strings.HasSuffix(users[len(users)-1], want) {
		t.Fatalf("model request user text = %d users, want the typed text then the paste", len(users))
	}
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("attachments after send = %d, want 0", len(a.atts.Peek()))
	}

	slashy := longPaste("/usr/local/bin/tool --flag\n")
	pasteInto(t, tt, slashy)
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 4)
	if got := a.turns.Peek()[2].text.Peek(); got != slashy {
		t.Fatalf("a folded paste starting with / was not sent as text (%d runes)", utf8.RuneCountInString(got))
	}
	if users := userTextsOf(fm.bodyAt(1)); len(users) == 0 || !strings.HasSuffix(users[len(users)-1], slashy) {
		t.Fatalf("model request user text = %d users, want the folded paste", len(users))
	}
}
