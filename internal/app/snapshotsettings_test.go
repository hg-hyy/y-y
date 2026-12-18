package app

import (
	"testing"

	"yy/internal/snapshot"
)

// TestSnapshotKeepSetting checks the snapshot quota setting: the default, the
// security page row, saving it to config.json and reloading it, refusing a
// value outside the range, and an empty field going back to the default.
func TestSnapshotKeepSetting(t *testing.T) {
	isolateProfile(t)
	if got := (config{}).snapshotKeep(); got != snapshot.KeepTurns {
		t.Fatalf("default snapshotKeep = %d, want %d", got, snapshot.KeepTurns)
	}
	tooBig := snapshot.MaxKeepTurns + 1
	if got := (config{Snapshot: snapshotConfig{KeepTurns: &tooBig}}).snapshotKeep(); got != snapshot.MaxKeepTurns {
		t.Fatalf("clamped snapshotKeep = %d, want %d", got, snapshot.MaxKeepTurns)
	}
	zero := 0
	if got := (config{Snapshot: snapshotConfig{KeepTurns: &zero}}).snapshotKeep(); got != snapshot.KeepTurns {
		t.Fatalf("zero snapshotKeep = %d, want default %d", got, snapshot.KeepTurns)
	}

	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Snapshots") || !tt.HasText("Snapshots kept per chat") {
		t.Fatalf("the snapshots card is missing: %q", tt.Texts())
	}
	if got := a.fSnapKeep.Peek(); got != "20" {
		t.Fatalf("form shows %q, want 20", got)
	}
	// A value outside the range keeps the dialog open and changes nothing.
	a.fSnapKeep.Set("500")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Snapshots kept per chat") {
		t.Fatal("an invalid snapshot quota closed the dialog")
	}
	if a.cfg.Snapshot.KeepTurns != nil {
		t.Fatalf("an invalid quota was stored: %d", *a.cfg.Snapshot.KeepTurns)
	}
	a.fSnapKeep.Set("5")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.cfg.snapshotKeep(); got != 5 {
		t.Fatalf("snapshotKeep after save = %d, want 5", got)
	}
	if got := loadConfig().snapshotKeep(); got != 5 {
		t.Fatalf("snapshotKeep after reload = %d, want 5", got)
	}
	// An empty field goes back to the default.
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.fSnapKeep.Set("")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Snapshot.KeepTurns != nil || a.cfg.snapshotKeep() != snapshot.KeepTurns {
		t.Fatalf("empty quota left %+v", a.cfg.Snapshot)
	}
}
