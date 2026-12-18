package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/audit"
)

// TestSecurityPageRevokesAndRestoresTrust changes a folder's trust from the
// security page: the state, config, offered skills and audit trail follow, and
// the folder's skills come back once it is trusted again.
func TestSecurityPageRevokesAndRestoresTrust(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".yy", "skills", "hello", "SKILL.md"),
		"---\nname: hello\ndescription: SAY HELLO\n---\nBe brief.\n")
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("(trusted)") || !tt.HasText("Revoke trust") {
		t.Fatalf("the security page does not offer revoking trust: %q", tt.Texts())
	}
	if got := a.skillsFor(a.cur); len(got) != 1 {
		t.Fatalf("skills of a trusted folder = %+v, want one", got)
	}
	clickInSettings(t, tt, "Revoke trust")
	p := a.projectByID(a.cur.proj)
	if p == nil || p.trusted || !p.trustAsked {
		t.Fatalf("project trust state = %+v, want asked and untrusted", p)
	}
	if tt.HasText("Revoke trust") || !tt.HasText("(not trusted)") {
		t.Fatalf("the security page did not show the revoked state: %q", tt.Texts())
	}
	raw, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"trusted": false`) {
		t.Errorf("config does not keep trusted=false:/n%s", raw)
	}
	if got := a.skillsFor(a.cur); len(got) != 0 {
		t.Fatalf("skills after revoking trust = %+v, want none", got)
	}
	if !hasAudit("trust", "revoked", dir) {
		t.Fatalf("no audit record of revoking trust: %+v", audit.Recent(50))
	}

	clickInSettings(t, tt, "Trust")
	if p := a.projectByID(a.cur.proj); p == nil || !p.trusted {
		t.Fatalf("project trust state = %+v, want trusted again", p)
	}
	if got := a.skillsFor(a.cur); len(got) != 1 {
		t.Fatalf("skills after trusting again = %+v, want one", got)
	}
	if !hasAudit("trust", "trusted", dir) {
		t.Fatalf("no audit record of trusting the folder: %+v", audit.Recent(50))
	}
}

// hasAudit reports whether the recent trail has an event with these fields.
func hasAudit(tool, action, detail string) bool {
	for _, e := range audit.Recent(100) {
		if e.Type == audit.TypeApproval && e.Tool == tool && e.Action == action &&
			strings.Contains(e.Detail, detail) {
			return true
		}
	}
	return false
}
