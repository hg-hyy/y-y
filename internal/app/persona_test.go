package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPersonaAppendedToInstructions checks a persona joins the end of the
// instructions while an empty persona leaves them byte for byte as before.
func TestPersonaAppendedToInstructions(t *testing.T) {
	isolateHome(t)
	const path = `C:\tmp\sessions\s1\transcript.json`
	plain := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	styled := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", Persona: "  Answer in pirate speak.  "})
	if got, want := styled.instructions(path), plain.instructions(path)+"\n\n"+personaNote("Answer in pirate speak."); got != want {
		t.Fatalf("persona instructions:\n%s\nwant:\n%s", got, want)
	}
	blank := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", Persona: "   "})
	if got, want := blank.instructions(path), plain.instructions(path); got != want {
		t.Fatalf("a blank persona changed the instructions:\n%s", got)
	}
}

// TestPersonaSettingSavesAndApplies types a persona in the settings card:
// Save writes it to config.json and the next instructions carry it.
func TestPersonaSettingSavesAndApplies(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Persona text"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Keep answers short.")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Persona != "Keep answers short." {
		t.Fatalf("saved persona = %q", a.cfg.Persona)
	}
	if got := loadConfig().Persona; got != "Keep answers short." {
		t.Fatalf("config.json persona = %q", got)
	}
	const path = `C:\tmp\transcript.json`
	if got := a.instructions(path); !strings.HasSuffix(got, "\n\n"+personaNote("Keep answers short.")) {
		t.Fatalf("the instructions do not end with the persona:\n%s", got)
	}
	// Reopening the dialog seeds the field from the saved persona.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.prefsUI().persona.Peek(); got != "Keep answers short." {
		t.Fatalf("the reopened dialog seeded persona %q", got)
	}
}

// TestInstructionsCardSavesAgentsMD types in the instructions card and
// saves it to the user's AGENTS.md; reopening reads it back.
func TestInstructionsCardSavesAgentsMD(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Instructions text"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Always answer in verse.")
	clickInSettings(t, tt, "Save instructions")
	tt.Frame()
	path := a.folderFor(a.cur).userFile()
	if path == "" {
		t.Fatal("no user instructions path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Always answer in verse." {
		t.Fatalf("AGENTS.md = %q", data)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.prefsUI().agentsMD.Peek(); got != "Always answer in verse." {
		t.Fatalf("the reopened dialog read %q from AGENTS.md", got)
	}
}
