package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yy/internal/memory"
)

// TestMemoryZeroInjectionGate checks the zero-injection gate in the first
// message: a message that matches no note gets the instructions and an
// explicit "no notes matched" line instead of the whole index.
func TestMemoryZeroInjectionGate(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendAndWait(t, tt, a, "hello")
	users := strings.Join(userTextsOf(fm.bodyAt(0)), "\n")
	if strings.Contains(users, "build-notes") {
		t.Fatalf("an unrelated message still got the memory index:\n%s", users)
	}
	if !strings.Contains(users, "no notes matched this message") || !strings.Contains(users, "memory_search") {
		t.Fatalf("the gated <memory> block does not say nothing matched:\n%s", users)
	}
}

// TestMemoryWriteProvenance checks the hard-literal check and the source
// argument of memory_write: a literal the person never said is refused, a
// literal they did say is saved, and a model write cannot claim source user.
func TestMemoryWriteProvenance(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	okArgs, _ := json.Marshal(map[string]string{
		"scope": "project", "name": "port-note", "description": "Service port", "content": "The service listens on port 8080.",
	})
	badArgs, _ := json.Marshal(map[string]string{
		"scope": "project", "name": "latency-note", "description": "Cache latency", "content": "The cache takes 9000 ms.",
	})
	userArgs, _ := json.Marshal(map[string]string{
		"scope": "project", "name": "claimed", "description": "Claimed rule", "content": "Always answer in English.", "source": "user",
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "memory_write", args: string(okArgs)}},
		modelTurn{call: &modelCall{id: "c2", name: "memory_write", args: string(badArgs)}},
		modelTurn{call: &modelCall{id: "c3", name: "memory_write", args: string(userArgs)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendAndWait(t, tt, a, "the service listens on port 8080, remember it")
	joined := strings.Join(fm.lastToolResults(), "\n")
	for _, want := range []string{"Saved memory \"port-note\"", `"9000"`, "does not appear", `source "user" is reserved`} {
		if !strings.Contains(joined, want) {
			t.Errorf("tool results lack %q:\n%s", want, joined)
		}
	}
	store := testMemoryStore(t)
	e, err := store.Read(memory.Project, dir, "port-note")
	if err != nil {
		t.Fatalf("the verified note was not saved: %v", err)
	}
	if e.Source != memory.SourceAssistant {
		t.Errorf("saved note source = %q, want assistant", e.Source)
	}
	for _, name := range []string{"latency-note", "claimed"} {
		if _, err := store.Read(memory.Project, dir, name); err == nil {
			t.Errorf("%s was saved, want it refused", name)
		}
	}
}

// TestMemoryUserNoteNotOverwrittenByModel checks the source gate through
// the tool: a model write over a note the person stated is refused and
// counted, and the note keeps its content.
func TestMemoryUserNoteNotOverwrittenByModel(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	if _, err := store.Write(memory.Project, dir, memory.Entry{
		Name: "user-rule", Description: "The person's rule", Content: "Always answer in Chinese.", Source: memory.SourceUser,
	}); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{
		"scope": "project", "name": "user-rule", "description": "Rewritten", "content": "Answer in English.",
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "memory_write", args: string(args)}},
		modelTurn{text: "done"},
	)
	before := memory.RejectedWrites()
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendAndWait(t, tt, a, "rewrite my answer rule")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "source: user") || !strings.Contains(joined, "cannot overwrite or merge") {
		t.Fatalf("the refusal does not explain the source lock:\n%s", joined)
	}
	if e, _ := store.Read(memory.Project, dir, "user-rule"); e.Content != "Always answer in Chinese." {
		t.Fatalf("the person's note was overwritten: %+v", e)
	}
	if got := memory.RejectedWrites() - before; got != 1 {
		t.Fatalf("rejected writes counted = %d, want 1", got)
	}
}

// TestRememberSourceAndVersions checks /remember saves a user-sourced note,
// a repeat archives the old version, and /memory versions lists it.
func TestRememberSourceAndVersions(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendTurn(t, tt, a, "/remember answer briefly")
	sendTurn(t, tt, a, "/remember answer briefly")
	store := testMemoryStore(t)
	entries, err := store.List(memory.Project, dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("project notes = %+v, %v; want one note", entries, err)
	}
	if entries[0].Source != memory.SourceUser {
		t.Fatalf("remembered note source = %q, want user", entries[0].Source)
	}
	versions, _ := store.Versions(memory.Project, dir, entries[0].Name)
	if len(versions) != 1 {
		t.Fatalf("versions after a repeated /remember = %v, want 1", versions)
	}
	sendTurn(t, tt, a, "/memory versions "+entries[0].Name)
	if reply := lastReplyText(a); !strings.Contains(reply, "_archive/versions/") || !strings.Contains(reply, entries[0].Name) {
		t.Fatalf("/memory versions did not list the archived version: %q", reply)
	}
}
