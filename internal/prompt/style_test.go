package prompt

import (
	"strings"
	"testing"
	"unicode/utf8"

	"yy/internal/toolsurface"
)

// TestNormalizeStyle checks that each spelling the settings or an older
// config may hold maps to its style, and anything else is the default.
func TestNormalizeStyle(t *testing.T) {
	cases := map[string]string{
		"":        StyleDefault,
		"  ":      StyleDefault,
		"bogus":   StyleDefault,
		"default": StyleDefault,
		"cute":    StyleCute,
		" CUTE ":  StyleCute,
		"可爱":      StyleCute,
		"lively":  StyleLively,
		"活泼":      StyleLively,
		"strict":  StyleStrict,
		"严谨":      StyleStrict,
		"serious": StyleStrict,
	}
	for in, want := range cases {
		if got := NormalizeStyle(in); got != want {
			t.Errorf("NormalizeStyle(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestStyleNote checks that the default style adds nothing, and each style
// adds one short line naming its tone and keeping facts exact.
func TestStyleNote(t *testing.T) {
	if got := StyleNote(StyleDefault); got != "" {
		t.Errorf("the default style note = %q, want empty", got)
	}
	if got := StyleNote("bogus"); got != "" {
		t.Errorf("an unknown style note = %q, want empty", got)
	}
	for style, want := range map[string]string{
		StyleCute:   "回复风格：可爱",
		StyleLively: "回复风格：活泼",
		StyleStrict: "回复风格：严谨",
	} {
		note := StyleNote(style)
		if !strings.HasPrefix(note, want) {
			t.Errorf("StyleNote(%q) = %q, want prefix %q", style, note, want)
		}
		if n := utf8.RuneCountInString(note); n > 70 {
			t.Errorf("StyleNote(%q) is %d characters, over 70", style, n)
		}
		for _, must := range []string{"准确", "其他语言"} {
			if !strings.Contains(note, must) {
				t.Errorf("StyleNote(%q) lacks %q: %s", style, must, note)
			}
		}
	}
}

// TestStyleNoteKeepsBudgets checks that adding a reply style to the longest
// prompts stays within the prompt budgets: the runtime prompt plus one style
// line stays under 1700 characters, and the unsafe prompt plus the line under
// 500.
func TestStyleNoteKeepsBudgets(t *testing.T) {
	const path = `C:\Users\me\AppData\Roaming\yy\sessions\s1\transcript.json`
	for _, style := range []string{StyleCute, StyleLively, StyleStrict} {
		note := StyleNote(style)
		if n := utf8.RuneCountInString(DefaultInstructions(toolsurface.Full(), path) + "\n\n" + note); n > 1700 {
			t.Errorf("%s: full-open prompt with style is %d characters, over 1700", style, n)
		}
		if n := utf8.RuneCountInString(BasicInstructions(path) + "\n\n" + note); n > 1700 {
			t.Errorf("%s: basic prompt with style is %d characters, over 1700", style, n)
		}
		if n := utf8.RuneCountInString(UnsafeInstructions(path) + "\n\n" + note); n > 500 {
			t.Errorf("%s: unsafe prompt with style is %d characters, over 500", style, n)
		}
	}
}
