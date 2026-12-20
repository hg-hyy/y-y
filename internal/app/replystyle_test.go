package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/prompt"
)

// TestReplyStyleSetting picks a reply style in the settings: the dialog
// keeps it until Save, Save writes reply_style to config.json and the next
// instructions carry the style line, and Cancel keeps the saved style.
func TestReplyStyleSetting(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	const path = `C:\tmp\transcript.json`
	if a.cfg.replyStyle() != prompt.StyleDefault {
		t.Fatalf("default reply style = %q, want the default", a.cfg.replyStyle())
	}
	if strings.Contains(a.instructions(path), "回复风格") {
		t.Fatal("the default instructions carry a reply style line")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Reply style"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Default", "Cute", "Lively", "Strict"} {
		if !tt.HasText(want) {
			t.Fatalf("the reply style drop-down lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Cute"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ReplyStyle != "" {
		t.Fatalf("the dialog applied the reply style %q before Save", a.cfg.ReplyStyle)
	}
	if !tt.HasText(replyStyleHint(prompt.StyleCute)) {
		t.Fatalf("the hint did not follow the style picked: %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ReplyStyle != prompt.StyleCute || a.cfg.replyStyle() != prompt.StyleCute {
		t.Fatalf("saved reply style = %q, want cute", a.cfg.ReplyStyle)
	}
	if cfg := loadConfig(); cfg.ReplyStyle != prompt.StyleCute || cfg.replyStyle() != prompt.StyleCute {
		t.Fatalf("config.json reply style = %q, want cute", cfg.ReplyStyle)
	}
	if got := a.instructions(path); !strings.HasSuffix(got, prompt.StyleNote(prompt.StyleCute)) {
		t.Fatalf("the instructions do not end with the cute style line:\n%s", got)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.fReplyStyle.Peek() != prompt.StyleCute {
		t.Fatalf("the reopened dialog seeded reply style %q, want cute", a.fReplyStyle.Peek())
	}
	// Cancel keeps the saved style when another is picked.
	if err := tt.Click("Reply style"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Strict"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ReplyStyle != prompt.StyleCute {
		t.Fatalf("Cancel changed the reply style to %q", a.cfg.ReplyStyle)
	}
}

// TestReplyStyleConfigDefaults checks that unknown reply style names fall
// back to the default tone, so a hand-edited config never breaks a run.
func TestReplyStyleConfigDefaults(t *testing.T) {
	for _, in := range []string{"", " ", "bogus", "default", "DEFAULT"} {
		if got := (config{ReplyStyle: in}).replyStyle(); got != prompt.StyleDefault {
			t.Fatalf("replyStyle(%q) = %q, want the default", in, got)
		}
	}
	for in, want := range map[string]string{
		"cute":   prompt.StyleCute,
		"可爱":     prompt.StyleCute,
		"lively": prompt.StyleLively,
		"活泼":     prompt.StyleLively,
		"strict": prompt.StyleStrict,
		"严谨":     prompt.StyleStrict,
	} {
		if got := (config{ReplyStyle: in}).replyStyle(); got != want {
			t.Fatalf("replyStyle(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestInstructionsCarryReplyStyle checks that the style line closes every
// prompt the app sends — the default and basic surfaces and unsafe mode —
// while the default style leaves them untouched.
func TestInstructionsCarryReplyStyle(t *testing.T) {
	isolateHome(t)
	const path = `C:\tmp\sessions\s1\transcript.json`
	base := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	plain := base.instructions(path)
	styled := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", ReplyStyle: prompt.StyleStrict})
	if got, want := styled.instructions(path), plain+"\n\n"+prompt.StyleNote(prompt.StyleStrict); got != want {
		t.Fatalf("strict instructions:\n%s\nwant:\n%s", got, want)
	}
	base.setUnsafe(true)
	styled.setUnsafe(true)
	if got, want := styled.instructions(path), base.instructions(path)+"\n\n"+prompt.StyleNote(prompt.StyleStrict); got != want {
		t.Fatalf("strict unsafe instructions:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(base.instructions(path), "UNSAFE") || strings.Contains(base.instructions(path), "回复风格") {
		t.Fatalf("the default unsafe instructions changed:\n%s", base.instructions(path))
	}
}
