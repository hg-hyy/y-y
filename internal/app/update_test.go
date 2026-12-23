package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// shortUpdateRetries makes the check's retry waits negligible for a test.
func shortUpdateRetries(t *testing.T) {
	t.Helper()
	old := updateRetryDelays
	t.Cleanup(func() { updateRetryDelays = old })
	updateRetryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
}

// TestUpdateCheckRetriesTransient: a check whose first tries fail with a
// dropped connection succeeds on a later try, without the person seeing
// the failure.
func TestUpdateCheckRetriesTransient(t *testing.T) {
	isolateProfile(t)
	shortUpdateRetries(t)
	oldEnabled, oldCheck := updatesEnabled, updatesCheck
	t.Cleanup(func() { updatesEnabled, updatesCheck = oldEnabled, oldCheck })
	updatesEnabled = func() bool { return true }
	var calls atomic.Int32
	updatesCheck = func(context.Context) (*pendingUpdate, error) {
		if calls.Add(1) < 3 {
			return nil, fmt.Errorf("mygo: checking for updates: Get %q: %w", "https://example.invalid/update.json", io.EOF)
		}
		return &pendingUpdate{version: "0.2.0", notes: "- Fixed"}, nil
	}
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	a.checkForUpdates(true)
	waitTerm(t, tt, "the check to retry and succeed", func() bool { return a.updateVer.Peek() == "0.2.0" })
	if got := calls.Load(); got != 3 {
		t.Fatalf("the check ran %d times, want 3", got)
	}
}

// TestUpdateCheckTransientFailure: a check that still fails with a dropped
// connection after its retries explains it plainly, and a failure that is
// not transient is not retried.
func TestUpdateCheckTransientFailure(t *testing.T) {
	isolateProfile(t)
	shortUpdateRetries(t)
	oldEnabled, oldCheck := updatesEnabled, updatesCheck
	t.Cleanup(func() { updatesEnabled, updatesCheck = oldEnabled, oldCheck })
	updatesEnabled = func() bool { return true }
	var calls atomic.Int32
	updatesCheck = func(context.Context) (*pendingUpdate, error) {
		calls.Add(1)
		return nil, fmt.Errorf("mygo: checking for updates: Get %q: %w", "https://example.invalid/update.json", io.EOF)
	}
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	a.checkForUpdates(true)
	waitTerm(t, tt, "the check to give up", func() bool { return !a.updateBusy.Peek() })
	if got, want := calls.Load(), int32(len(updateRetryDelays)+1); got != want {
		t.Fatalf("the check ran %d times, want %d", got, want)
	}
	if note := a.updateNote.Peek(); !strings.Contains(note, "connection") || strings.Contains(note, "EOF") {
		t.Fatalf("the failure note reads %q", note)
	}
}

// TestUpdateNotesShowCurrentVersion: with no update pending, the release
// notes card shows every item of what the running version changed, whole.
func TestUpdateNotesShowCurrentVersion(t *testing.T) {
	isolateProfile(t)
	stubUpdates(t, true, nil, nil, nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	openUpdateSettings(t, a, tt)
	waitTerm(t, tt, "the check to end", func() bool { return !a.updateBusy.Peek() })
	tt.Frame()
	items := updateNoteItems(currentReleaseNotes(Version))
	if len(items) < 2 {
		t.Fatalf("the embedded changelog has %d notes for the running version, want the whole list", len(items))
	}
	clickInSettings(t, tt, "Release notes")
	tt.Frame()
	for _, item := range items {
		if !tt.HasText(item) {
			t.Fatalf("the card does not show the note %q: %q", item, tt.Texts())
		}
	}
}

// TestReleaseNotesChinese checks the Chinese changelog covers the newest
// version and that a Chinese interface shows its notes instead of the
// English ones.
func TestReleaseNotesChinese(t *testing.T) {
	isolateProfile(t)
	newest := latestVersion(changelogMD)
	if newest == "" || releaseNotesFor(changelogZH, newest) == "" {
		t.Fatalf("changelog.zh.md has no section for the newest version %q", newest)
	}
	stubUpdates(t, true, nil, nil, nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "zh"})
	t.Cleanup(func() { setInterfaceLanguage("en") })
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	notes := currentReleaseNotes(Version)
	if !strings.Contains(notes, "窗口快捷键") {
		t.Fatalf("Chinese release notes = %q, want the Chinese section", notes)
	}
	if got := localizedReleaseNotes(newest, "## "+newest+"\n\n- English only"); strings.Contains(got, "English only") {
		t.Fatalf("a Chinese interface showed the English notes: %q", got)
	}
	if got := localizedReleaseNotes("9.9.9", "English only"); got != "English only" {
		t.Fatalf("unknown version notes = %q, want the feed's notes", got)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitTerm(t, tt, "the check to end", func() bool { return !a.updateBusy.Peek() })
	tt.Frame()
	clickInSettings(t, tt, "更新内容")
	tt.Frame()
	if !tt.HasText("窗口快捷键") {
		t.Fatalf("the Chinese card does not show the Chinese notes: %q", tt.Texts())
	}
}

// TestReleaseNotesFor reads a version's section out of a changelog, in
// the heading shapes a Keep a Changelog file uses, skipping headings in
// code fences.
func TestReleaseNotesFor(t *testing.T) {
	const doc = "# Changelog\n\n## [2.0.0] - 2026-01-02\n\n- Big\n\n```\n## 1.0.0\n```\n\n## 1.0.0\n\n- First\n"
	if got, want := releaseNotesFor(doc, "2.0.0"), "- Big\n\n```\n## 1.0.0\n```"; got != want {
		t.Fatalf("notes of 2.0.0 = %q, want %q", got, want)
	}
	if got, want := releaseNotesFor(doc, "v1.0.0"), "- First"; got != want {
		t.Fatalf("notes of v1.0.0 = %q, want %q", got, want)
	}
	if got := releaseNotesFor(doc, "9.9.9"); got != "" {
		t.Fatalf("notes of a missing version = %q, want empty", got)
	}
}
