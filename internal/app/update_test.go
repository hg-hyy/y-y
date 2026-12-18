package app

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
)

// stubUpdates stands in for the updater for one test: it says whether
// updates are enabled, and what a check returns. It returns the install
// call the check hands out, when there is one, so a test can see what
// installing does.
func stubUpdates(t *testing.T, enabled bool, up *pendingUpdate, err error, relaunched *atomic.Int32) {
	t.Helper()
	oldEnabled, oldCheck, oldRelaunch := updatesEnabled, updatesCheck, updatesRelaunch
	t.Cleanup(func() {
		updatesEnabled, updatesCheck, updatesRelaunch = oldEnabled, oldCheck, oldRelaunch
	})
	updatesEnabled = func() bool { return enabled }
	updatesCheck = func(context.Context) (*pendingUpdate, error) { return up, err }
	updatesRelaunch = func() {
		if relaunched != nil {
			relaunched.Add(1)
		}
	}
}

// openUpdateSettings opens the settings: the general page holds the
// updates area, and opening the dialog asks the feed.
func openUpdateSettings(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// TestSettingsUpdatesPage shows the version of this build in the updates
// area of the general page, and says that a development build cannot
// update itself.
func TestSettingsUpdatesPage(t *testing.T) {
	isolateProfile(t)
	stubUpdates(t, false, nil, nil, nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Updates") {
		t.Fatalf("the settings lack the updates area: %q", tt.Texts())
	}
	if !tt.HasText("yy v" + Version) {
		t.Fatalf("the updates area does not name the version: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Check for updates")
	if !tt.HasText("This build cannot update itself") {
		t.Fatalf("a manual check said nothing about a build without updates: %q", tt.Texts())
	}
}

// TestUpdateFoundAndInstalled: a check offers the new version with its
// notes, installing it shows progress and restarts yy into it.
func TestUpdateFoundAndInstalled(t *testing.T) {
	isolateProfile(t)
	var relaunched atomic.Int32
	up := &pendingUpdate{
		version: "0.2.0",
		notes:   "## 0.2.0\n\n- Faster search",
		install: func(ctx context.Context, progress func(downloaded, total int64)) error {
			progress(50, 100)
			return nil
		},
	}
	stubUpdates(t, true, up, nil, &relaunched)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	openUpdateSettings(t, a, tt)
	waitTerm(t, tt, "the update to be offered", func() bool { return a.updateVer.Peek() == "0.2.0" })
	tt.Frame()
	if !tt.HasText("Release notes") {
		t.Fatalf("the updates area lacks the release notes item: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Release notes")
	tt.Frame()
	if !tt.HasText("Faster search") {
		t.Fatalf("the release notes are not shown: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Install and restart")
	waitTerm(t, tt, "the update to install", func() bool { return relaunched.Load() == 1 })
	tt.Frame()
	if !tt.HasText("installed") {
		t.Fatalf("the page does not say the update was installed: %q", tt.Texts())
	}
}

// TestUpdateInstallFailure: an install that fails keeps the old version
// and says why on the page.
func TestUpdateInstallFailure(t *testing.T) {
	isolateProfile(t)
	up := &pendingUpdate{
		version: "0.2.0",
		install: func(ctx context.Context, progress func(downloaded, total int64)) error {
			return errors.New("signature mismatch")
		},
	}
	stubUpdates(t, true, up, nil, nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	openUpdateSettings(t, a, tt)
	waitTerm(t, tt, "the update to be offered", func() bool { return a.updateVer.Peek() == "0.2.0" })
	clickInSettings(t, tt, "Install and restart")
	waitTerm(t, tt, "the install to fail", func() bool {
		return strings.Contains(a.updateNote.Peek(), "signature mismatch")
	})
	tt.Frame()
	if a.updateVer.Peek() != "0.2.0" {
		t.Fatal("the failed update was forgotten, so it cannot be tried again")
	}
	if !tt.HasText("Install and restart") {
		t.Fatalf("the install button is gone after a failure: %q", tt.Texts())
	}
}

// TestUpdateCheckError reports a manual check that failed, and keeps an
// automatic one quiet.
func TestUpdateCheckError(t *testing.T) {
	isolateProfile(t)
	stubUpdates(t, true, nil, errors.New("offline"), nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	a.checkForUpdates(false)
	waitTerm(t, tt, "the automatic check to end", func() bool { return !a.updateBusy.Peek() })
	if note := a.updateNote.Peek(); note != "" {
		t.Fatalf("an automatic check spoke up: %q", note)
	}
	a.checkForUpdates(true)
	waitTerm(t, tt, "the manual check to report", func() bool {
		return strings.Contains(a.updateNote.Peek(), "offline")
	})
}

// TestUpdateRolledBackNotice tells the person once about an update that
// did not start.
func TestUpdateRolledBackNotice(t *testing.T) {
	isolateProfile(t)
	old := updatesRolledBack
	t.Cleanup(func() { updatesRolledBack = old })
	updatesRolledBack = func() string { return "0.2.0" }
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	a.reportRolledBack()
	tt.Frame()
	if note := a.updateNote.Peek(); !strings.Contains(note, "0.2.0") || !strings.Contains(note, Version) {
		t.Fatalf("the rollback notice reads %q", note)
	}
}
