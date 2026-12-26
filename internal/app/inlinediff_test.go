// The inline diff under a file call: its lines, its fold, and quoting a
// line into the composer.
package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestInlineDiffLines checks a small edit keeps the changed lines with
// their old and new numbers and two lines of context around them.
func TestInlineDiffLines(t *testing.T) {
	oldText := "a\nb\nc\nd\ne\nf\ng\nh\n"
	newText := "a\nb\nc\nd\nE\nf\ng\nh\n"
	lines, more := inlineDiffLines(oldText, newText, inlineDiffMaxLines)
	if more != 0 {
		t.Fatalf("more = %d, want 0", more)
	}
	// The changed line (e -> E) with two lines of context each side.
	if len(lines) != 6 {
		t.Fatalf("lines = %d, want 6 with context: %+v", len(lines), lines)
	}
	if lines[0].Kind != diffSame || lines[0].OldNo != 3 || lines[0].NewNo != 3 || lines[0].Text != "c" {
		t.Fatalf("first line = %+v", lines[0])
	}
	if lines[2].Kind != diffRemoved || lines[2].OldNo != 5 || lines[2].NewNo != 0 || lines[2].Text != "e" {
		t.Fatalf("removed line = %+v", lines[2])
	}
	if lines[3].Kind != diffAdded || lines[3].NewNo != 5 || lines[3].OldNo != 0 || lines[3].Text != "E" {
		t.Fatalf("added line = %+v", lines[3])
	}
	if lines[5].Kind != diffSame || lines[5].OldNo != 7 || lines[5].NewNo != 7 || lines[5].Text != "g" {
		t.Fatalf("last line = %+v", lines[5])
	}
}

// TestInlineDiffLinesCaps checks a new file shows its first 20 lines as
// added and reports the rest, and a changed file far apart keeps two
// separate hunks with context.
func TestInlineDiffLinesCaps(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		b.WriteString("line ")
		b.WriteByte(byte('a' + i%26))
		b.WriteByte('\n')
	}
	lines, more := inlineDiffLines("", b.String(), inlineDiffMaxLines)
	if len(lines) != inlineDiffMaxLines || more != 30-inlineDiffMaxLines {
		t.Fatalf("new file: lines = %d, more = %d, want %d and %d", len(lines), more, inlineDiffMaxLines, 30-inlineDiffMaxLines)
	}
	if lines[0].Kind != diffAdded || lines[0].NewNo != 1 || lines[19].NewNo != 20 {
		t.Fatalf("new file line numbers = %+v .. %+v", lines[0], lines[19])
	}

	var oldB, newB strings.Builder
	for i := 1; i <= 40; i++ {
		line := fmt.Sprintf("row %d\n", i)
		oldB.WriteString(line)
		if i == 10 || i == 35 {
			newB.WriteString(fmt.Sprintf("changed %d\n", i))
		} else {
			newB.WriteString(line)
		}
	}
	lines, more = inlineDiffLines(oldB.String(), newB.String(), inlineDiffMaxLines)
	if more != 0 {
		t.Fatalf("two hunks: more = %d, want 0", more)
	}
	// Each change keeps 2 lines each side: 6 lines per hunk, 12 in all.
	if len(lines) != 12 {
		t.Fatalf("two hunks: lines = %d, want 12: %+v", len(lines), lines)
	}
	if lines[0].OldNo != 8 || lines[2].Kind != diffRemoved || lines[3].Kind != diffAdded || lines[3].NewNo != 10 {
		t.Fatalf("first hunk = %+v", lines[:6])
	}
	if lines[6].OldNo != 33 || lines[8].Kind != diffRemoved || lines[9].Kind != diffAdded || lines[9].NewNo != 35 {
		t.Fatalf("second hunk = %+v", lines[6:])
	}

	// An unchanged edit shows no diff.
	if lines, more := inlineDiffLines("same\n", "same\n", inlineDiffMaxLines); len(lines) != 0 || more != 0 {
		t.Fatalf("unchanged edit = %+v more %d, want nothing", lines, more)
	}
}

// TestStepInlineDiffCard checks a file call shows its inline diff under the
// step, with the file's name and counts, that the header folds it away and
// opens it again, and that the block stays within 20 lines and 360 px.
func TestStepInlineDiffCard(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	a.addStep(reply, "call-1", "Edited ", "main.go", "")
	a.setStepCall(reply, "call-1", "edit_file",
		`{"path":"main.go","old_text":"func a() {\n\treturn 1\n}","new_text":"func a() {\n\treturn 2\n}"}`)
	a.setStepResult(reply, "call-1", "Edited main.go")
	a.stepFold(reply).Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	for _, want := range []string{"main.go", "Hide diff", "return 1", "return 2"} {
		if !tt.HasText(want) {
			t.Fatalf("the inline diff lacks %q: %q", want, tt.Texts())
		}
	}
	// The block is folded away by the header control and opened again.
	if err := tt.Click("Hide diff"); err != nil {
		t.Fatalf("press Hide diff: %v", err)
	}
	tt.Frame()
	if tt.HasText("return 1") || tt.HasText("return 2") {
		t.Fatalf("the folded inline diff still shows its lines: %q", tt.Texts())
	}
	if !tt.HasText("Show diff") {
		t.Fatalf("the folded inline diff lost its Show diff control: %q", tt.Texts())
	}
	if err := tt.Click("Show diff"); err != nil {
		t.Fatalf("press Show diff: %v", err)
	}
	tt.Frame()
	if !tt.HasText("return 1") || !tt.HasText("return 2") {
		t.Fatalf("the reopened inline diff lacks its lines: %q", tt.Texts())
	}
	// The scroll box never grows past the 360 px limit.
	if r, ok := tt.Find("Quote line 2"); !ok || r.H <= 0 || r.H > 360 {
		t.Fatalf("diff line = %+v (found %v), want within the 360 px block", r, ok)
	}
	// Pressing a diff line quotes it into the composer.
	if err := tt.Click("Quote line 2"); err != nil {
		t.Fatalf("press a diff line: %v", err)
	}
	if got := a.draft.Peek(); !strings.Contains(got, "> main.go:2") || !strings.Contains(got, "return 1") {
		t.Fatalf("draft after quoting = %q, want a Markdown quote of the line", got)
	}
}

// TestStepInlineDiffCapsAt20 checks a large write_file shows only the first
// 20 lines of its inline diff and points at the panel for the rest.
func TestStepInlineDiffCapsAt20(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	var b strings.Builder
	for i := 0; i < 30; i++ {
		b.WriteString("func f() {}\n")
	}
	raw, _ := json.Marshal(map[string]string{"path": "big.go", "content": b.String()})
	a.addStep(reply, "call-1", "Wrote ", "big.go", "")
	a.setStepCall(reply, "call-1", "write_file", string(raw))
	a.stepFold(reply).Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("… 10 more lines (open in panel)") {
		t.Fatalf("the capped inline diff lacks the panel pointer: %q", tt.Texts())
	}
	// Only 20 rows: line 20 is there, line 21 is not. Assert exact row labels
	// instead of bare digits ("21" also matches clock stamps like "08:21").
	if _, ok := tt.Find("Quote line 20"); !ok {
		t.Fatalf("the inline diff lacks line 20 row: %q", tt.Texts())
	}
	if _, ok := tt.Find("Quote line 21"); ok {
		t.Fatalf("the inline diff shows line 21 past the 20-line cap: %q", tt.Texts())
	}
}

// TestQuoteDiffLine checks quoting a diff line appends a Markdown quote to
// what the composer already holds, with a new line for the comment.
func TestQuoteDiffLine(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	a.draft.Set("please check this")
	a.quoteDiffLine("/work/pkg/main.go", 12, "  return nil  ")
	got := a.draft.Peek()
	if !strings.Contains(got, "> ") || !strings.Contains(got, "main.go:12") ||
		!strings.Contains(got, "return nil") || !strings.HasSuffix(got, "\n") {
		t.Fatalf("draft = %q, want the old draft and a quoted line", got)
	}
	if !strings.HasPrefix(got, "please check this\n> ") {
		t.Fatalf("draft = %q, want the old text kept first", got)
	}
	a.draft.Set("")
	a.quoteDiffLine("/work/a.go", 3, "")
	if got := a.draft.Peek(); !strings.Contains(got, "a.go:3") || strings.HasSuffix(got, " \n") {
		t.Fatalf("empty line quote = %q", got)
	}
}
