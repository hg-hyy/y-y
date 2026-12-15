package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func makeSession(t *testing.T, root, id string, meta transcript.Meta) string {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestListOrderAndSkip(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	makeSession(t, root, "a", transcript.Meta{Title: "old", CreatedAt: old, UpdatedAt: old})
	makeSession(t, root, "b", transcript.Meta{Title: "new", CreatedAt: old, UpdatedAt: time.Now()})
	makeSession(t, root, "c", transcript.Meta{Title: "middle", CreatedAt: old, UpdatedAt: time.Now().Add(-time.Hour)})
	// A folder without meta but with a transcript is dated by the transcript.
	dir := filepath.Join(root, "d")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "transcript.json"), `{"items":[]}`)
	stamp := time.Now().Add(-30 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "transcript.json"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	// An empty folder and hidden folders are skipped.
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	makeSession(t, filepath.Join(root, ".trash"), "deleted", transcript.Meta{Title: "trash", UpdatedAt: time.Now()})

	infos, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, in := range infos {
		ids = append(ids, in.ID)
	}
	if got := strings.Join(ids, ","); got != "b,d,c,a" {
		t.Fatalf("order = %s, want b,d,c,a", got)
	}
	if infos[0].Meta.Title != "new" || infos[0].Dir != filepath.Join(root, "b") {
		t.Fatalf("first info = %+v", infos[0])
	}

	// A missing root is an empty list, not an error.
	if got, err := List(filepath.Join(root, "nope")); err != nil || len(got) != 0 {
		t.Fatalf("missing root = %v, %v", got, err)
	}
}

func TestForkCopiesIndependently(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	dir := makeSession(t, root, "src", transcript.Meta{Title: "chat", CreatedAt: now, UpdatedAt: now, Pinned: true, Turn: 2})
	writeFile(t, filepath.Join(dir, "transcript.json"), `{"items":[{"role":"user","contents":[{"type":"text","text":"hello"}]}]}`)
	if err := AppendEvent(dir, Event{Type: "turn_end", Turn: 1}); err != nil {
		t.Fatal(err)
	}

	info, err := Fork(root, "src", "copy")
	if err != nil {
		t.Fatal(err)
	}
	if info.ID != "copy" || info.Meta.Title != "chat (fork)" || info.Meta.Pinned {
		t.Fatalf("fork info = %+v", info)
	}
	if !info.Meta.UpdatedAt.After(now.Add(-time.Second)) {
		t.Fatalf("fork UpdatedAt = %v, want now", info.Meta.UpdatedAt)
	}
	raw, err := os.ReadFile(filepath.Join(info.Dir, "transcript.json"))
	if err != nil || !strings.Contains(string(raw), "hello") {
		t.Fatalf("forked transcript = %q, %v", raw, err)
	}
	// Changing the copy leaves the original alone.
	writeFile(t, filepath.Join(info.Dir, "transcript.json"), `{"items":[]}`)
	orig, err := os.ReadFile(filepath.Join(dir, "transcript.json"))
	if err != nil || !strings.Contains(string(orig), "hello") {
		t.Fatalf("original transcript changed: %q, %v", orig, err)
	}
	// The fork's journal records where it came from.
	evs, err := Events(info.Dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ev := range evs {
		if ev.Type == "fork" && ev.Text == "src" {
			found = true
		}
	}
	if !found {
		t.Fatalf("fork journal = %+v", evs)
	}

	if _, err := Fork(root, "missing", "x"); err == nil {
		t.Fatal("fork of a missing session succeeded")
	}
	if _, err := Fork(root, "src", "copy"); err == nil {
		t.Fatal("fork over an existing session succeeded")
	}
	if _, err := Fork(root, "../escape", "x"); err == nil {
		t.Fatal("fork with a bad id succeeded")
	}
}

func TestDeleteTrashOrRemove(t *testing.T) {
	root := t.TempDir()
	dir := makeSession(t, root, "gone", transcript.Meta{Title: "gone"})
	if err := Delete(root, "gone", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("trashed session still at %s: %v", dir, err)
	}
	trashed := filepath.Join(TrashDir(root), "gone")
	if raw, err := os.ReadFile(filepath.Join(trashed, "meta.json")); err != nil || !strings.Contains(string(raw), "gone") {
		t.Fatalf("trashed meta = %q, %v", raw, err)
	}
	// A second session with the same id goes beside the first, not over it.
	dir2 := makeSession(t, root, "gone", transcript.Meta{Title: "second"})
	if err := Delete(root, "gone", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir2); !os.IsNotExist(err) {
		t.Fatal("second session was not moved")
	}
	entries, err := os.ReadDir(TrashDir(root))
	if err != nil || len(entries) != 2 {
		t.Fatalf("trash entries = %v, %v", entries, err)
	}
	// With the trash off the folder is removed outright.
	dir3 := makeSession(t, root, "direct", transcript.Meta{Title: "direct"})
	if err := Delete(root, "direct", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir3); !os.IsNotExist(err) {
		t.Fatalf("direct delete left %s", dir3)
	}
	// Deleting what is not there is fine.
	if err := Delete(root, "nope", true); err != nil {
		t.Fatal(err)
	}
	if err := Delete(root, "nope", false); err != nil {
		t.Fatal(err)
	}
	// The list no longer shows deleted sessions.
	infos, err := List(root)
	if err != nil || len(infos) != 0 {
		t.Fatalf("list after deletes = %v, %v", infos, err)
	}
}

func TestJournalAppendAndRead(t *testing.T) {
	dir := t.TempDir()
	if evs, err := Events(dir); err != nil || len(evs) != 0 {
		t.Fatalf("missing journal = %v, %v", evs, err)
	}
	if err := AppendEvent(dir, Event{Type: "turn_start", Turn: 1}); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(dir, Event{Type: "turn_end", Turn: 1, Text: "done"}); err != nil {
		t.Fatal(err)
	}
	// A broken line is skipped, not fatal.
	f, err := os.OpenFile(JournalPath(dir), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("not json\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := AppendEvent(dir, Event{Type: "rename", Text: "new name"}); err != nil {
		t.Fatal(err)
	}
	evs, err := Events(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 || evs[0].Type != "turn_start" || evs[0].Turn != 1 || evs[1].Text != "done" || evs[2].Type != "rename" {
		t.Fatalf("events = %+v", evs)
	}
	if evs[0].At.IsZero() {
		t.Fatal("event has no timestamp")
	}
}

func textMsg(role message.Role, text string) *message.Message {
	return &message.Message{Role: role, Contents: message.Contents{&message.TextContent{Text: text}}}
}

func callMsg(ids ...string) *message.Message {
	m := &message.Message{Role: message.RoleAssistant}
	for _, id := range ids {
		m.Contents = append(m.Contents, &message.FunctionCallContent{CallID: id, Name: "read_file", Arguments: `{"path":"a.txt"}`})
	}
	return m
}

func resultMsg(id, result string) *message.Message {
	return &message.Message{Role: message.RoleTool, Contents: message.Contents{
		&message.FunctionResultContent{CallID: id, Result: result},
	}}
}

func resultString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func shape(items []*message.Message) string {
	var parts []string
	for _, m := range items {
		for _, c := range m.Contents {
			switch v := c.(type) {
			case *message.TextContent:
				parts = append(parts, string(m.Role)+":text:"+v.Text)
			case *message.FunctionCallContent:
				parts = append(parts, string(m.Role)+":call:"+v.CallID)
			case *message.FunctionResultContent:
				parts = append(parts, string(m.Role)+":result:"+v.CallID+":"+resultString(v.Result))
			}
		}
	}
	return strings.Join(parts, "|")
}

func TestRepairItemsTable(t *testing.T) {
	user := textMsg(message.RoleUser, "hi")
	cases := []struct {
		name    string
		mode    RepairMode
		in      []*message.Message
		want    string
		changed bool
	}{
		{
			name: "paired call is left alone",
			in:   []*message.Message{user, callMsg("c1"), resultMsg("c1", "ok"), textMsg(message.RoleAssistant, "done")},
			want: "user:text:hi|assistant:call:c1|tool:result:c1:ok|assistant:text:done",
		},
		{
			name:    "missing result gets a note",
			mode:    RepairNote,
			in:      []*message.Message{user, callMsg("c1"), textMsg(message.RoleAssistant, "done")},
			want:    "user:text:hi|assistant:call:c1|tool:result:c1:" + NoResultText("read_file") + "|assistant:text:done",
			changed: true,
		},
		{
			name:    "missing result dropped in drop mode",
			mode:    RepairDrop,
			in:      []*message.Message{user, callMsg("c1"), textMsg(message.RoleAssistant, "done")},
			want:    "user:text:hi|assistant:text:done",
			changed: true,
		},
		{
			name:    "one of two results missing",
			mode:    RepairNote,
			in:      []*message.Message{user, callMsg("c1", "c2"), resultMsg("c1", "ok"), textMsg(message.RoleAssistant, "done")},
			want:    "user:text:hi|assistant:call:c1|assistant:call:c2|tool:result:c1:ok|tool:result:c2:" + NoResultText("read_file") + "|assistant:text:done",
			changed: true,
		},
		{
			name:    "stray result is dropped",
			mode:    RepairNote,
			in:      []*message.Message{user, resultMsg("ghost", "stale"), textMsg(message.RoleAssistant, "done")},
			want:    "user:text:hi|assistant:text:done",
			changed: true,
		},
		{
			name:    "call with text keeps its text in drop mode",
			mode:    RepairDrop,
			in:      []*message.Message{user, {Role: message.RoleAssistant, Contents: message.Contents{&message.TextContent{Text: "let me look"}, &message.FunctionCallContent{CallID: "c1", Name: "read_file"}}}},
			want:    "user:text:hi|assistant:text:let me look",
			changed: true,
		},
		{
			name:    "unknown result beside a known one is dropped",
			mode:    RepairNote,
			in:      []*message.Message{user, callMsg("c1"), {Role: message.RoleTool, Contents: message.Contents{&message.FunctionResultContent{CallID: "c1", Result: "ok"}, &message.FunctionResultContent{CallID: "c9", Result: "ghost"}}}},
			want:    "user:text:hi|assistant:call:c1|tool:result:c1:ok",
			changed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, changed := RepairItemsWith(tc.in, tc.mode)
			if changed != tc.changed {
				t.Fatalf("changed = %v, want %v", changed, tc.changed)
			}
			if got := shape(out); got != tc.want {
				t.Fatalf("shape =\n%s\nwant\n%s", got, tc.want)
			}
			// Repairing again changes nothing.
			again, changed2 := RepairItemsWith(out, tc.mode)
			if changed2 {
				t.Fatalf("second repair changed items:\n%s", shape(again))
			}
		})
	}
}

func TestRepairStoreWritesTranscript(t *testing.T) {
	root := t.TempDir()
	dir := makeSession(t, root, "crash", transcript.Meta{Title: "crash", Turn: 1})
	writeFile(t, filepath.Join(dir, "transcript.json"), `{"items":[
		{"Role":"user","Contents":[{"Text":"read a.txt","Type":"text"}]},
		{"Role":"assistant","Contents":[{"Arguments":"{\"path\":\"a.txt\"}","CallID":"call-1","Name":"read_file","Type":"functionCall"}]}
	]}`)

	changed, err := Repair(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("Repair did not report the change")
	}
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 3 {
		t.Fatalf("repaired items = %d, want 3", len(st.Items))
	}
	last := st.Items[2]
	if last.Role != message.RoleTool || len(last.Contents) != 1 {
		t.Fatalf("last item = %+v", last)
	}
	rc, ok := last.Contents[0].(*message.FunctionResultContent)
	if !ok || rc.CallID != "call-1" || rc.Result != "[harness] this tool call has no result: read_file" {
		t.Fatalf("repaired result = %+v", last.Contents[0])
	}
	// The repaired transcript is on disk and a second repair is a no-op.
	changed, err = Repair(dir)
	if err != nil || changed {
		t.Fatalf("second Repair = %v, %v", changed, err)
	}
	// A session without a transcript is untouched.
	if changed, err := Repair(t.TempDir()); err != nil || changed {
		t.Fatalf("Repair of an empty folder = %v, %v", changed, err)
	}
}

// TestJournalConcurrentAppends checks parallel writers never lose or tear a
// line: the journal is one file shared by every session.
func TestJournalConcurrentAppends(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				if err := AppendEvent(dir, Event{Type: "note", Text: fmt.Sprintf("%d-%d", i, j)}); err != nil {
					t.Errorf("append: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
	events, err := Events(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 200 {
		t.Fatalf("journal holds %d events, want 200", len(events))
	}
}
