// The output clipper: head and tail lines with the middle counted, SGR
// state kept across the cut, and the reasoning window's tail and preview.
package app

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// numberedLines makes n lines reading "line 0" to "line n-1".
func numberedLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	return lines
}

// TestClipOutputKeepsHeadAndTail checks a long output keeps its first 60
// and last 140 lines with the omitted count between them, drops the
// middle, and adds no escape sequences of its own.
func TestClipOutputKeepsHeadAndTail(t *testing.T) {
	out := clipOutput(strings.Join(numberedLines(300), "\n"))
	for _, want := range []string{"line 0\n", "line 59\n", "\nline 160\n", "line 299"} {
		if !strings.Contains(out, want) {
			t.Fatalf("clipped output lacks %q", want)
		}
	}
	for _, gone := range []string{"line 60\n", "line 100\n", "line 159\n"} {
		if strings.Contains(out, gone) {
			t.Fatalf("clipped output kept a middle line %q", gone)
		}
	}
	marker := fmt.Sprintf(tr("… (%d lines omitted) …", "…（省略 %d 行）…"), 100)
	if !strings.Contains(out, marker) {
		t.Fatalf("clipped output lacks the omitted marker %q:\n%s", marker, out)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("clipped output without colors got escape sequences")
	}
	if !strings.HasPrefix(out, "line 0\n") || !strings.HasSuffix(out, "line 299") {
		t.Fatalf("clipped output does not start at the head or end at the tail")
	}
}

// TestClipOutputShortStaysWhole checks output of up to 200 lines is only
// cut at detailMaxRunes, with no omitted marker, and CRLF is folded.
func TestClipOutputShortStaysWhole(t *testing.T) {
	text := strings.Join(numberedLines(200), "\r\n")
	out := clipOutput(text)
	if strings.Contains(out, "omitted") || strings.Contains(out, "省略") {
		t.Fatalf("output within 200 lines was cut: %q", out)
	}
	if strings.Contains(out, "\r") {
		t.Fatal("CRLF was not folded")
	}
	if !strings.Contains(out, "line 199") {
		t.Fatal("the last line was lost")
	}
	// One line more crosses the limit: exactly one line is omitted.
	out = clipOutput(strings.Join(numberedLines(201), "\n"))
	if !strings.Contains(out, "line 61\n") || strings.Contains(out, "line 60\n") {
		t.Fatalf("201 lines kept the wrong middle:\n%s", out)
	}
	if !strings.Contains(out, fmt.Sprintf(tr("… (%d lines omitted) …", "…（省略 %d 行）…"), 1)) {
		t.Fatal("201 lines did not count the single omitted line")
	}
}

// TestClipOutputKeepsSGRAcrossTheCut checks a color opened before the cut
// is closed at the head, restored for the tail, and reset at the end; a
// color reset in the omitted middle is not restored.
func TestClipOutputKeepsSGRAcrossTheCut(t *testing.T) {
	lines := numberedLines(300)
	lines[0] = "\x1b[31m" + lines[0]
	out := clipOutput(strings.Join(lines, "\n"))
	marker := fmt.Sprintf(tr("… (%d lines omitted) …", "…（省略 %d 行）…"), 100)
	headEnd := "\x1b[0m\n" + marker
	if !strings.Contains(out, "line 59\n"+headEnd) && !strings.Contains(out, "line 59"+headEnd) {
		t.Fatalf("the head's open color was not closed before the marker: %q", out)
	}
	after := out[strings.Index(out, marker)+len(marker):]
	if !strings.HasPrefix(after, "\n\x1b[31mline 160") {
		t.Fatalf("the tail did not restore the open color: %q", after[:min(len(after), 40)])
	}
	if !strings.HasSuffix(out, "line 299\x1b[0m") {
		t.Fatalf("the tail did not end with a reset: %q", out[len(out)-20:])
	}

	// A reset inside the omitted middle ends the color: the tail gets none.
	lines = numberedLines(300)
	lines[0] = "\x1b[31m" + lines[0]
	lines[100] = "\x1b[0m" + lines[100]
	out = clipOutput(strings.Join(lines, "\n"))
	if strings.Count(out, "\x1b[31m") != 1 {
		t.Fatalf("a color reset in the middle was restored: %q", out)
	}
	if !strings.HasSuffix(out, "line 299") {
		t.Fatal("the tail ends with a reset it did not need")
	}

	// A color opened in the middle reaches the tail.
	lines = numberedLines(300)
	lines[120] = "\x1b[32m" + lines[120]
	out = clipOutput(strings.Join(lines, "\n"))
	after = out[strings.Index(out, marker)+len(marker):]
	if !strings.HasPrefix(after, "\n\x1b[32mline 160") {
		t.Fatalf("a color opened in the middle was not carried into the tail: %q", after[:min(len(after), 40)])
	}
	if !strings.HasSuffix(out, "\x1b[0m") {
		t.Fatal("a tail with an open color did not end with a reset")
	}
}

// TestClipOutputCapsLongParts checks very long kept lines are cut by
// runes with the count said on the same line.
func TestClipOutputCapsLongParts(t *testing.T) {
	lines := numberedLines(300)
	lines[0] = strings.Repeat("a", outputHeadRunes+500)
	lines[299] = strings.Repeat("b", outputTailRunes+1000)
	out := clipOutput(strings.Join(lines, "\n"))
	if !strings.Contains(out, tr("more characters", "个字符")) {
		t.Fatalf("the long head line was not counted: %q", out[:min(len(out), 80)])
	}
	if !strings.Contains(out, tr("earlier characters", "前面还有")) {
		t.Fatal("the long tail line was not counted")
	}
}

// TestSGRState checks which SGR sequences stay active: plain sets add up,
// resets clear, a reset with a set keeps only the set, and other escapes
// are ignored.
func TestSGRState(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"none", []string{"plain", "text"}, ""},
		{"open", []string{"\x1b[31mred"}, "\x1b[31m"},
		{"two sets", []string{"\x1b[1m\x1b[31m"}, "\x1b[1m\x1b[31m"},
		{"reset", []string{"\x1b[31mred\x1b[0m"}, ""},
		{"bare reset", []string{"\x1b[31mred\x1b[m"}, ""},
		{"reset then set", []string{"\x1b[31mred\x1b[0;32m"}, "\x1b[0;32m"},
		{"set then reset in one", []string{"\x1b[32;0m"}, ""},
		{"not sgr", []string{"\x1b[2J\x1b[31m"}, "\x1b[31m"},
		{"across lines", []string{"\x1b[34m", "text", "\x1b[1m"}, "\x1b[34m\x1b[1m"},
	}
	for _, c := range cases {
		if got := sgrState(c.lines); got != c.want {
			t.Errorf("%s: sgrState = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestThinkTailAndPreview checks the live reasoning window keeps the last
// lines, and the closed fold previews the first non-empty line, shortened.
func TestThinkTailAndPreview(t *testing.T) {
	if got := thinkTail("a\nb\nc\nd\n", 3); got != "b\nc\nd" {
		t.Errorf("thinkTail = %q, want the last three lines", got)
	}
	if got := thinkTail("a\r\nb\r\n\r\n", 3); got != "a\nb" {
		t.Errorf("thinkTail = %q, want CRLF folded and trailing blank lines dropped", got)
	}
	if got := thinkTail(" \n\n", 3); got != "" {
		t.Errorf("thinkTail of blank text = %q, want empty", got)
	}
	if got := thinkTail("a\nb", 0); got != "" {
		t.Errorf("thinkTail with n=0 = %q, want empty", got)
	}
	if got := thinkPreview("\n\n  first line  \nsecond line", thinkPreviewMax); got != "first line" {
		t.Errorf("thinkPreview = %q, want the first non-empty line", got)
	}
	long := strings.Repeat("x", thinkPreviewMax*2)
	if got := thinkPreview(long, thinkPreviewMax); got == long {
		t.Error("thinkPreview did not shorten a long line")
	}
	got := thinkPreview(long, thinkPreviewMax)
	if !strings.HasSuffix(got, "…") {
		t.Errorf("thinkPreview of a long line = %q, want it marked with an ellipsis", got)
	}
	// OneLineText keeps max runes and adds the ellipsis after them.
	if n := utf8.RuneCountInString(got); n > thinkPreviewMax+1 {
		t.Errorf("thinkPreview kept %d runes, want at most %d", n, thinkPreviewMax+1)
	}
}
