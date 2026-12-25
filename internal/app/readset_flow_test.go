package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/audit"
)

func shaOfFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestWriteBeforeReadEndToEnd runs write_file through the real agent: a new
// file is written directly, an existing file the chat never read is refused
// (audited, disk unchanged), reading it first lets the write through, and a
// file this chat wrote itself may be written again.
func TestWriteBeforeReadEndToEnd(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	existing := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(existing, []byte("original content"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := shaOfFile(t, existing)
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w1", name: "write_file", args: `{"path":"notes.txt","content":"clobbered"}`}},
		modelTurn{text: "could not write"},
		modelTurn{call: &modelCall{id: "w2", name: "write_file", args: `{"path":"fresh.txt","content":"created"}`}},
		modelTurn{text: "created"},
		modelTurn{call: &modelCall{id: "r1", name: "read_file", args: `{"path":"notes.txt"}`}},
		modelTurn{call: &modelCall{id: "w3", name: "write_file", args: `{"path":"notes.txt","content":"updated"}`}},
		modelTurn{text: "updated"},
		modelTurn{call: &modelCall{id: "w4", name: "write_file", args: `{"path":"notes.txt","content":"rewritten"}`}},
		modelTurn{text: "rewritten"},
		modelTurn{call: &modelCall{id: "w5", name: "write_file", args: `{"path":"fresh.txt","content":"fresh again"}`}},
		modelTurn{text: "fresh again"},
	)
	a, tt := projectApp(t, dir, baseURL)
	auditBefore := len(audit.Recent(500))

	// Turn 1: a blind overwrite of an existing file is refused and kept.
	sendTurn(t, tt, a, "overwrite notes")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "was not read in this session") || !strings.Contains(joined, "read_file") {
		t.Fatalf("tool result = %q, want the read-before-write refusal", joined)
	}
	if got := shaOfFile(t, existing); got != original {
		t.Fatalf("the refused write changed notes.txt (sha %s -> %s)", original, got)
	}
	entries := audit.Recent(500)
	if len(entries) <= auditBefore {
		t.Fatalf("audit has %d entries, want new ones after the refusal", len(entries))
	}
	refused := false
	for _, e := range entries[auditBefore:] {
		if e.Type == audit.TypeFile && e.Tool == "write_file" && e.Action == "refused" &&
			e.Detail == "notes.txt" && e.Session == a.cur.sid {
			refused = true
		}
	}
	if !refused {
		t.Fatalf("audit entries after the refusal = %+v, want file/write_file/refused of notes.txt", entries[auditBefore:])
	}

	// Turn 2: a new file is written directly.
	sendTurn(t, tt, a, "create fresh")
	if data, err := os.ReadFile(filepath.Join(dir, "fresh.txt")); err != nil || string(data) != "created" {
		t.Fatalf("fresh.txt = %q, %v; want created", data, err)
	}

	// Turn 3: reading the file first lets the write through.
	sendTurn(t, tt, a, "read notes then update")
	if data, err := os.ReadFile(existing); err != nil || string(data) != "updated" {
		t.Fatalf("notes.txt = %q, %v; want updated", data, err)
	}

	// Turn 4: a file this chat wrote is known, so writing it again passes.
	sendTurn(t, tt, a, "rewrite notes")
	if data, err := os.ReadFile(existing); err != nil || string(data) != "rewritten" {
		t.Fatalf("notes.txt = %q, %v; want rewritten", data, err)
	}
	results := fm.lastToolResults()
	if len(results) == 0 || strings.Contains(results[len(results)-1], "was not read in this session") {
		t.Fatalf("latest tool result = %v, want the rewrite to pass", results)
	}

	// Turn 5: a file this chat created is known without reading it back, so
	// rewriting it in the same chat passes.
	sendTurn(t, tt, a, "rewrite fresh")
	results = fm.lastToolResults()
	if len(results) == 0 || strings.Contains(results[len(results)-1], "was not read in this session") {
		t.Fatalf("latest tool result = %v, want the fresh rewrite to pass", results)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "fresh.txt")); err != nil || string(data) != "fresh again" {
		t.Fatalf("fresh.txt = %q, %v; want fresh again", data, err)
	}
}

// TestWriteUnreadOverwriteApprovedInDialog checks the second recovery path:
// the person explicitly allows the overwrite in the approval dialog, so the
// write goes ahead even though the chat never read the file.
func TestWriteUnreadOverwriteApprovedInDialog(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	existing := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(existing, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "notes.txt", "content": "approved overwrite"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w1", name: "write_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "overwrite notes")
	waitDialog(t, tt, a)
	if !tt.HasText("Overwrite file: notes.txt") {
		t.Fatalf("the dialog does not say the write overwrites: %q", tt.Texts())
	}
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if data, err := os.ReadFile(existing); err != nil || string(data) != "approved overwrite" {
		t.Fatalf("notes.txt = %q, %v; want the explicitly approved overwrite", data, err)
	}
}

// TestReadSetIsPerChat checks two chats of the same project do not share
// their read sets: a file read in chat A is still refused in chat B.
func TestReadSetIsPerChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	existing := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(existing, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := shaOfFile(t, existing)
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "r1", name: "read_file", args: `{"path":"notes.txt"}`}},
		modelTurn{text: "read"},
		modelTurn{call: &modelCall{id: "w1", name: "write_file", args: `{"path":"notes.txt","content":"from b"}`}},
		modelTurn{text: "done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sidA := a.cur.sid
	sendTurn(t, tt, a, "read notes")
	a.newChat()
	tt.Frame()
	if a.cur.sid == sidA {
		t.Fatal("the second chat reused the first chat's session")
	}
	sendTurn(t, tt, a, "overwrite notes")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "was not read in this session") {
		t.Fatalf("tool result = %q, want the refusal in the second chat", joined)
	}
	if got := shaOfFile(t, existing); got != original {
		t.Fatalf("chat B overwrote a file only chat A read (sha %s -> %s)", original, got)
	}
}

// TestReadSetStoreSeparatesSessions checks the store hands each session its
// own set and the same session its existing one.
func TestReadSetStoreSeparatesSessions(t *testing.T) {
	var s readSetStore
	first := s.forSession("chat-a")
	second := s.forSession("chat-b")
	p := filepath.Join(t.TempDir(), "x.txt")
	first.Add(p)
	if !first.Has(p) {
		t.Fatal("chat-a lost its own read path")
	}
	if second.Has(p) {
		t.Fatal("chat-b saw chat-a's read path")
	}
	if s.forSession("chat-a") != first {
		t.Fatal("chat-a got a different read set on the second lookup")
	}
	if s.forSession("chat-b") == first {
		t.Fatal("chat-b shares chat-a's read set")
	}
}
