package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/sandbox"
	"yy/internal/tools"
)

// TestClassifyWriteFailure checks each deterministic write failure maps to
// its class and next step, and unknown errors are left alone.
func TestClassifyWriteFailure(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantClass string
		wantHint  string
		wantOK    bool
	}{
		{"unread overwrite", fmt.Errorf("%w: note.txt", tools.ErrUnreadOverwrite), "unread", "call read_file", true},
		{"sandbox outside", &sandbox.Denied{Path: "/x", Root: "/w", Mode: sandbox.WorkspaceWrite}, "sandbox", "outside the workspace", true},
		{"protected folder", &sandbox.Protected{Path: "/home/.yy/config.json"}, "protected", "~/.yy", true},
		{"rule denied", &sandbox.RuleDenied{}, "rule", "path rule", true},
		{"edit empty", &tools.EditFailure{Kind: tools.EditEmpty, Msg: "old_text is empty"}, "edit-empty", "write_file", true},
		{"edit same", &tools.EditFailure{Kind: tools.EditNoChange, Msg: "same"}, "edit-same", "identical", true},
		{"edit not found", &tools.EditFailure{Kind: tools.EditNotFound, Msg: "not found"}, "edit-notfound", "call read_file", true},
		{"edit ambiguous", &tools.EditFailure{Kind: tools.EditAmbiguous, Msg: "matches 2 places"}, "edit-multi", "replace_all=true", true},
		{"edit missing file", fmt.Errorf("%w: a.txt", tools.ErrEditFileMissing), "missing", "does not exist", true},
		{"edit folder", fmt.Errorf("a %w", tools.ErrEditTargetFolder), "folder", "folder", true},
		{"edit too large", fmt.Errorf("%w (200 KB > 100 KB)", tools.ErrEditTooLarge), "large", "too large", true},
		{"unknown", errors.New("disk full"), "", "", false},
	}
	for _, tc := range cases {
		fix, ok := classifyWriteFailure("write_file", "note.txt", tc.err)
		if ok != tc.wantOK {
			t.Fatalf("%s: ok = %v, want %v", tc.name, ok, tc.wantOK)
		}
		if !ok {
			continue
		}
		if fix.class != tc.wantClass {
			t.Fatalf("%s: class = %q, want %q", tc.name, fix.class, tc.wantClass)
		}
		if !strings.Contains(fix.hint, tc.wantHint) {
			t.Fatalf("%s: hint = %q, want it to mention %q", tc.name, fix.hint, tc.wantHint)
		}
	}
}

// TestClassifyReadFailure checks a read refused by the workspace boundary or
// a path rule gets the next step that names how to move the workspace, and
// ordinary read failures are left alone.
func TestClassifyReadFailure(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantClass string
		wantHint  string
		wantOK    bool
	}{
		{"sandbox outside", fmt.Errorf("read refused: %w", &sandbox.Denied{Path: "/x", Root: "/w", Mode: sandbox.WorkspaceWrite}), "sandbox", "open that folder as a project", true},
		{"rule denied", fmt.Errorf("read refused: %w", &sandbox.RuleDenied{}), "rule", "path rule", true},
		{"missing file", errors.New("file not found: a.txt"), "", "", false},
	}
	for _, tc := range cases {
		fix, ok := classifyReadFailure("read_file", "a.txt", tc.err)
		if ok != tc.wantOK {
			t.Fatalf("%s: ok = %v, want %v", tc.name, ok, tc.wantOK)
		}
		if !ok {
			continue
		}
		if fix.class != tc.wantClass || !strings.Contains(fix.hint, tc.wantHint) {
			t.Fatalf("%s: class=%q hint=%q, want class %q and hint mentioning %q", tc.name, fix.class, fix.hint, tc.wantClass, tc.wantHint)
		}
	}
}

// TestReadOutsideWorkspaceTellsHowToSwitch runs the real agent: a read_file
// outside the workspace is refused with a next step that names the project
// and sandbox ways to move the workspace, a retry is told to stop, and the
// outside file is never read.
func TestReadOutsideWorkspaceTellsHowToSwitch(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("outside content"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func(id string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "read_file", args: fmt.Sprintf(`{"path":%q}`, secret)}}
	}
	fm, baseURL := newFakeModel(t, read("call-1"), read("call-2"), modelTurn{text: "all done"})
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "read the file outside the workspace")

	res := fm.lastToolResults()
	if len(res) != 2 {
		t.Fatalf("tool results = %d (%q), want 2", len(res), res)
	}
	if !strings.Contains(res[0], "outside the workspace") || !strings.Contains(res[0], "Next step:") ||
		!strings.Contains(res[0], "open that folder as a project") || !strings.Contains(res[0], "Sandbox mode") {
		t.Fatalf("outside read refusal = %q, want the reason and how to move the workspace", res[0])
	}
	if strings.Contains(res[0], "outside content") {
		t.Fatal("the file outside the workspace was read")
	}
	if !strings.Contains(res[1], "Stop retrying") || strings.Contains(res[1], "Next step:") {
		t.Fatalf("repeated outside read = %q, want it told to stop", res[1])
	}
}

// TestWriteFailureGivesOneCorrection checks an unread overwrite gets one
// deterministic next step, a blind retry is told to stop, and after a real
// read the write goes through: the read set is never bypassed.
func TestWriteFailureGivesOneCorrection(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("old content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	write := func(id, content string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "write_file", args: fmt.Sprintf(`{"path":"note.txt","content":%q}`, content)}}
	}
	fm, baseURL := newFakeModel(t,
		write("call-1", "new content"),
		write("call-2", "new content"),
		modelTurn{call: &modelCall{id: "call-3", name: "read_file", args: `{"path":"note.txt"}`}},
		write("call-4", "new content"),
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "update note.txt")

	res := fm.lastToolResults()
	if len(res) != 4 {
		t.Fatalf("tool results = %d (%q), want 4", len(res), res)
	}
	if !strings.Contains(res[0], "was not read in this session") || !strings.Contains(res[0], "Next step: call read_file") {
		t.Fatalf("first refusal = %q, want the reason and the next step", res[0])
	}
	if !strings.Contains(res[1], "Stop retrying") || strings.Contains(res[1], "Next step:") {
		t.Fatalf("blind retry = %q, want it told to stop", res[1])
	}
	if strings.Contains(res[2], "Next step:") {
		t.Fatalf("read result = %q, want no correction", res[2])
	}
	if !strings.Contains(res[3], "Wrote") || strings.Contains(res[3], "Next step:") {
		t.Fatalf("write after read = %q, want success", res[3])
	}
	got, err := os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "new content" {
		t.Fatalf("note.txt = %q, err %v", got, err)
	}
}

// TestEditFailureGivesCorrections checks ambiguous, missing and empty edits
// each get their own next step, and a valid edit then succeeds.
func TestEditFailureGivesCorrections(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("alpha\nbeta\nalpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit := func(id, args string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "edit_file", args: args}}
	}
	fm, baseURL := newFakeModel(t,
		edit("call-1", `{"path":"note.txt","old_text":"alpha","new_text":"gamma"}`),
		edit("call-2", `{"path":"note.txt","old_text":"missing","new_text":"x"}`),
		edit("call-3", `{"path":"note.txt","old_text":"","new_text":"x"}`),
		edit("call-4", `{"path":"note.txt","old_text":"beta","new_text":"gamma"}`),
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "edit note.txt")

	res := fm.lastToolResults()
	if len(res) != 4 {
		t.Fatalf("tool results = %d (%q), want 4", len(res), res)
	}
	if !strings.Contains(res[0], "matches 2 places") || !strings.Contains(res[0], "Next step:") || !strings.Contains(res[0], "replace_all=true") {
		t.Fatalf("ambiguous edit = %q, want the ambiguity and replace_all hint", res[0])
	}
	if !strings.Contains(res[1], "was not found") || !strings.Contains(res[1], "Next step: call read_file") {
		t.Fatalf("missing old_text = %q, want the read_file hint", res[1])
	}
	if !strings.Contains(res[2], "old_text is empty") || !strings.Contains(res[2], "Next step:") || !strings.Contains(res[2], "write_file") {
		t.Fatalf("empty old_text = %q, want the write_file hint", res[2])
	}
	if !strings.Contains(res[3], "Edited") || strings.Contains(res[3], "Next step:") {
		t.Fatalf("valid edit = %q, want success", res[3])
	}
	got, err := os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "alpha\ngamma\nalpha\n" {
		t.Fatalf("note.txt = %q, err %v", got, err)
	}
}

// TestWriteCorrectionNeverBypassesSandbox checks a write outside the
// workspace gets a hint naming the sandbox, a retry is told to stop, and the
// file is never created.
func TestWriteCorrectionNeverBypassesSandbox(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"../escape.txt","content":"bad"}`}},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: `{"path":"../escape.txt","content":"bad"}`}},
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "write outside")

	res := fm.lastToolResults()
	if len(res) != 2 {
		t.Fatalf("tool results = %d (%q), want 2", len(res), res)
	}
	if !strings.Contains(res[0], "outside the workspace") || !strings.Contains(res[0], "Next step:") {
		t.Fatalf("sandbox refusal = %q, want the reason and the next step", res[0])
	}
	if !strings.Contains(res[1], "Stop retrying") || strings.Contains(res[1], "Next step:") {
		t.Fatalf("repeated sandbox refusal = %q, want it told to stop", res[1])
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Fatal("the refused write still created the file")
	}
}
