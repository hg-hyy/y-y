package app

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/guard"
	"yy/internal/yyhome"
)

// TestSecurityPageProgramBlacklist checks the program blacklist card of the
// security page: adding a program, switching it off and on, deleting it,
// clearing the list and confirming an unsigned file.
func TestSecurityPageProgramBlacklist(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if !tt.HasText("Program blacklist") || !tt.HasText("No blocked programs yet.") {
		t.Fatalf("the program blacklist card is missing: %q", tt.Texts())
	}
	a.guard.program.Set("C:\\Windows\\System32\\curl.exe")
	tt.Frame()
	clickInSettings(t, tt, "Block program")
	tt.Frame()
	list, signed, err := guard.Programs()
	if err != nil || !signed || len(list) != 1 || list[0].Name != "curl" {
		t.Fatalf("after Block program: %+v signed=%v err=%v", list, signed, err)
	}
	if !tt.HasText("curl") {
		t.Fatalf("the blocked program is not listed: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Disable")
	list, _, _ = guard.Programs()
	if len(list) != 1 || !list[0].Disabled {
		t.Fatalf("Disable left %+v", list)
	}
	clickInSettings(t, tt, "Enable")
	list, _, _ = guard.Programs()
	if len(list) != 1 || list[0].Disabled {
		t.Fatalf("Enable left %+v", list)
	}
	clickInSettings(t, tt, "Delete")
	tt.Frame()
	list, _, _ = guard.Programs()
	if len(list) != 0 || !tt.HasText("No blocked programs yet.") {
		t.Fatalf("Delete left %+v, texts %q", list, tt.Texts())
	}
	// An unsigned file is flagged and can be confirmed.
	home, _ := yyhome.Dir()
	if err := os.WriteFile(filepath.Join(home, "program_blacklist.json"),
		[]byte(`{"programs":[{"name":"wget"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.guardChanged()
	tt.Frame()
	if !tt.HasText("changed outside yy") || !tt.HasText("Confirm blacklist") {
		t.Fatalf("an unsigned blacklist is not flagged: %q", tt.Texts())
	}
	if err := tt.Click("Confirm blacklist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, signed, _ := guard.Programs(); !signed {
		t.Fatal("Confirm blacklist did not sign the file")
	}
}
