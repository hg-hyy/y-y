package tools

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"yy/internal/sandbox"
)

func testWorkspace(t *testing.T) (Workspace, *History, string) {
	t.Helper()
	root := t.TempDir()
	h := NewHistory(filepath.Join(t.TempDir(), "history"))
	return Workspace{Root: root, Sandbox: sandbox.WorkspaceWrite, History: h}, h, root
}

func TestApplyTextEdit(t *testing.T) {
	cases := []struct {
		name       string
		content    string
		oldText    string
		newText    string
		replaceAll bool
		want       string
		wantCount  int
		wantLine   int
		wantErr    string
	}{
		{
			name:      "unique match",
			content:   "a\nb\nc\n",
			oldText:   "b",
			newText:   "B",
			want:      "a\nB\nc\n",
			wantCount: 1, wantLine: 2,
		},
		{
			name:      "multi line block",
			content:   "one\ntwo\nthree\n",
			oldText:   "one\ntwo",
			newText:   "1\n2",
			want:      "1\n2\nthree\n",
			wantCount: 1, wantLine: 1,
		},
		{
			name:    "multiple matches need replace_all",
			content: "x\ny\nx\n",
			oldText: "x",
			newText: "z",
			wantErr: "matches 2 places (lines 1/3)",
		},
		{
			name:       "replace_all changes every match",
			content:    "x\ny\nx\n",
			oldText:    "x",
			newText:    "z",
			replaceAll: true,
			want:       "z\ny\nz\n",
			wantCount:  2, wantLine: 1,
		},
		{
			name:    "not found names the first line",
			content: "hello\nworld\n",
			oldText: "missing line",
			newText: "x",
			wantErr: "old_text was not found",
		},
		{
			name:    "empty old_text",
			content: "abc",
			oldText: "",
			newText: "x",
			wantErr: "old_text is empty",
		},
		{
			name:    "identical old and new",
			content: "abc",
			oldText: "abc",
			newText: "abc",
			wantErr: "the same",
		},
		{
			name:      "crlf content and lf old_text",
			content:   "a\r\nb\r\nc\r\n",
			oldText:   "b\nc",
			newText:   "B\nC",
			want:      "a\nB\nC\n",
			wantCount: 1, wantLine: 2,
		},
		{
			name:      "crlf old_text on lf content",
			content:   "a\nb\n",
			oldText:   "a\r\nb",
			newText:   "A\nB",
			want:      "A\nB\n",
			wantCount: 1, wantLine: 1,
		},
		{
			name:      "bom stripped before matching",
			content:   "\ufefftitle\n",
			oldText:   "title",
			newText:   "Title",
			want:      "Title\n",
			wantCount: 1, wantLine: 1,
		},
		{
			name:    "first line of a missing old_text is in the error",
			content: "abc",
			oldText: "line one\nline two",
			newText: "x",
			wantErr: "first line of old_text: line one",
		},
		{
			name:       "replace_all reports the total count",
			content:    "a a a a",
			oldText:    "a",
			newText:    "b",
			replaceAll: true,
			want:       "b b b b",
			wantCount:  4, wantLine: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ApplyTextEdit(tc.content, tc.oldText, tc.newText, tc.replaceAll)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("ApplyTextEdit succeeded with %q, want error containing %q", got.Updated, tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %q, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ApplyTextEdit failed: %v", err)
			}
			if got.Updated != tc.want {
				t.Errorf("updated = %q, want %q", got.Updated, tc.want)
			}
			if got.Count != tc.wantCount {
				t.Errorf("count = %d, want %d", got.Count, tc.wantCount)
			}
			if got.Line != tc.wantLine {
				t.Errorf("line = %d, want %d", got.Line, tc.wantLine)
			}
		})
	}
}

func TestEditFileKeepsFileShape(t *testing.T) {
	t.Run("crlf is kept", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		path := filepath.Join(root, "win.txt")
		if err := os.WriteFile(path, []byte("a\r\nb\r\nc\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := w.Edit("win.txt", "b", "B", false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "replaced 1") || !strings.Contains(out, "line 2") {
			t.Errorf("result = %q", out)
		}
		data, _ := os.ReadFile(path)
		if string(data) != "a\r\nB\r\nc\r\n" {
			t.Errorf("file = %q, want CRLF preserved", data)
		}
	})

	t.Run("no trailing newline is kept", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		path := filepath.Join(root, "nonewline.txt")
		os.WriteFile(path, []byte("a\nb"), 0o644)
		if _, err := w.Edit("nonewline.txt", "b", "B", false); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if string(data) != "a\nB" {
			t.Errorf("file = %q, want no trailing newline", data)
		}
	})

	t.Run("gb18030 is kept", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		path := filepath.Join(root, "cn.txt")
		original, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("第一行\n第二行\n"))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(path, original, 0o644)
		if _, err := w.Edit("cn.txt", "第二行", "改过的第二行", false); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		want, _ := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("第一行\n改过的第二行\n"))
		if !bytes.Equal(data, want) {
			t.Errorf("file bytes = % x, want GB18030 % x", data, want)
		}
	})

	t.Run("utf-8 bom is kept", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		path := filepath.Join(root, "bom.txt")
		os.WriteFile(path, []byte("\xef\xbb\xbfhello\n"), 0o644)
		if _, err := w.Edit("bom.txt", "hello", "hi", false); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) || !bytes.HasSuffix(data, []byte("hi\n")) {
			t.Errorf("file = % x, want BOM kept and text replaced", data)
		}
	})

	t.Run("missing file is refused", func(t *testing.T) {
		w, _, _ := testWorkspace(t)
		_, err := w.Edit("nope.txt", "a", "b", false)
		if err == nil || !strings.Contains(err.Error(), "file not found") {
			t.Fatalf("error = %v, want file not found", err)
		}
	})

	t.Run("over 8MB is refused", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		path := filepath.Join(root, "big.txt")
		big := bytes.Repeat([]byte("a"), MaxEditBytes+1)
		if err := os.WriteFile(path, big, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := w.Edit("big.txt", "a", "b", false)
		if err == nil || !strings.Contains(err.Error(), "too large") {
			t.Fatalf("error = %v, want too large", err)
		}
	})

	t.Run("old_text not found is refused", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello\n"), 0o644)
		_, err := w.Edit("a.txt", "goodbye", "x", false)
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("error = %v, want not found", err)
		}
	})

	t.Run("the old content is kept and can be restored", func(t *testing.T) {
		w, h, root := testWorkspace(t)
		path := filepath.Join(root, "a.txt")
		os.WriteFile(path, []byte("before\n"), 0o644)
		if _, err := w.Edit("a.txt", "before", "after", false); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(path); string(data) != "after\n" {
			t.Fatalf("file = %q, want after", data)
		}
		entry, ok := h.Latest(path)
		if !ok {
			t.Fatal("no saved copy after edit")
		}
		if entry.Note != "edit_file" || !entry.Existed || entry.Size != int64(len("before\n")) {
			t.Errorf("entry = %+v", entry)
		}
		if err := h.Restore(entry.ID); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(path); string(data) != "before\n" {
			t.Errorf("restored file = %q, want before", data)
		}
	})
}

func TestWriteFile(t *testing.T) {
	t.Run("creates folders and reports a new file", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		out, err := w.Write(filepath.Join("notes", "a.md"), "hello")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Wrote") || !strings.Contains(out, "new file") {
			t.Errorf("result = %q", out)
		}
		if data, _ := os.ReadFile(filepath.Join(root, "notes", "a.md")); string(data) != "hello" {
			t.Errorf("file = %q", data)
		}
	})

	t.Run("overwriting keeps the old content", func(t *testing.T) {
		w, h, root := testWorkspace(t)
		path := filepath.Join(root, "a.txt")
		os.WriteFile(path, []byte("old"), 0o644)
		out, err := w.Write("a.txt", "new")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "previous content") {
			t.Errorf("result = %q", out)
		}
		if _, ok := h.Latest(path); !ok {
			t.Fatal("no saved copy after overwrite")
		}
	})
}

func TestSandboxRefusesTraversalAndWritesNothing(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"relative traversal", filepath.Join("..", "..", "escape.txt")},
		{"windows traversal", `..\..\Windows\System32\yy-test.dll`},
	}
	if runtime.GOOS != "windows" {
		cases = cases[:1]
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, h, root := testWorkspace(t)
			if _, err := w.Write(tc.path, "bad"); err == nil {
				t.Fatalf("Write(%q) was allowed", tc.path)
			} else if !strings.Contains(err.Error(), "outside the workspace") {
				t.Errorf("error = %v", err)
			}
			if _, err := w.Edit(tc.path, "a", "b", false); err == nil {
				t.Fatalf("Edit(%q) was allowed", tc.path)
			}
			if _, err := w.Read(tc.path, 0, 0); err == nil {
				t.Fatalf("Read(%q) was allowed", tc.path)
			}
			// Nothing was created anywhere near the workspace or in history.
			if list := h.List(""); len(list) != 0 {
				t.Errorf("history has %d entries after refused writes", len(list))
			}
			parent := filepath.Join(filepath.Dir(root), "escape.txt")
			if _, err := os.Stat(parent); err == nil {
				t.Errorf("a file was created outside the workspace: %s", parent)
			}
		})
	}

	t.Run("absolute path outside is refused", func(t *testing.T) {
		w, _, _ := testWorkspace(t)
		outside := filepath.Join(t.TempDir(), "x.txt")
		if _, err := w.Write(outside, "bad"); err == nil {
			t.Fatal("absolute write outside the workspace was allowed")
		}
		if _, err := os.Stat(outside); err == nil {
			t.Fatal("the outside file was created")
		}
	})

	t.Run("unsafe mode lifts the write sandbox", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		w.Sandbox = sandbox.Off
		path := filepath.Join(root, "sub", "..", "ok.txt")
		if _, err := w.Write(path, "fine"); err != nil {
			t.Fatalf("Write with sandbox off: %v", err)
		}
	})
}

func TestReadFile(t *testing.T) {
	t.Run("rejects a binary extension", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "a.exe"), []byte("MZ"), 0o644)
		_, err := w.Read("a.exe", 0, 0)
		if err == nil || !strings.Contains(err.Error(), "text files") {
			t.Fatalf("error = %v, want a text type complaint", err)
		}
	})

	t.Run("missing file and outside path differ", func(t *testing.T) {
		w, _, _ := testWorkspace(t)
		_, missing := w.Read("nope.txt", 0, 0)
		_, outside := w.Read(filepath.Join("..", "..", "etc", "passwd"), 0, 0)
		if missing == nil || !strings.Contains(missing.Error(), "file not found") {
			t.Fatalf("missing error = %v", missing)
		}
		if outside == nil || !strings.Contains(outside.Error(), "outside the workspace") {
			t.Fatalf("outside error = %v", outside)
		}
		if missing.Error() == outside.Error() {
			t.Fatal("missing and outside report the same message")
		}
	})

	t.Run("normalizes crlf and strips bom", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "a.txt"), []byte("\xef\xbb\xbfa\r\nb\r\n"), 0o644)
		out, err := w.Read("a.txt", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "\r") || strings.Contains(out, "\ufeff") {
			t.Errorf("output still has CR or BOM: %q", out)
		}
		if !strings.Contains(out, "[a.txt]") || !strings.Contains(out, "a\nb\n") {
			t.Errorf("output = %q", out)
		}
	})

	t.Run("long file is cut with an offset hint", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		text := strings.Repeat("0123456789", ReadLimitRunes/10+5)
		os.WriteFile(filepath.Join(root, "long.txt"), []byte(text), 0o644)
		out, err := w.Read("long.txt", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "offset=") || !strings.Contains(out, "partial") {
			t.Errorf("no continuation hint in %q", out)
		}
		if !strings.Contains(out, text[:ReadLimitRunes]) {
			t.Error("the first chunk is not the start of the file")
		}
		next, err := w.Read("long.txt", ReadLimitRunes, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(next, "from character") {
			t.Errorf("second chunk = %q", next)
		}
	})

	t.Run("offset past the end is an error", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "a.txt"), []byte("short"), 0o644)
		_, err := w.Read("a.txt", 100, 0)
		if err == nil || !strings.Contains(err.Error(), "past the end") {
			t.Fatalf("error = %v, want past the end", err)
		}
	})

	t.Run("tail shows the last lines", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "a.txt"), []byte("1\n2\n3\n4\n5\n\n"), 0o644)
		out, err := w.Read("a.txt", 0, 2)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "last 2 of 5 lines") || !strings.HasSuffix(out, "4\n5") {
			t.Errorf("tail output = %q", out)
		}
	})

	t.Run("gb18030 file reads as text", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		data, _ := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("中文内容\n"))
		os.WriteFile(filepath.Join(root, "cn.txt"), data, 0o644)
		out, err := w.Read("cn.txt", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "中文内容") {
			t.Errorf("output = %q", out)
		}
	})
}

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir)
	path := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(path, []byte("v1"), 0o644)

	e1, err := h.Capture(path, "s1", "first")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("v2"), 0o644)
	time.Sleep(5 * time.Millisecond)
	e2, err := h.Capture(path, "s1", "second")
	if err != nil {
		t.Fatal(err)
	}
	if e1.ID == e2.ID {
		t.Fatal("two captures got the same id")
	}
	list := h.List(path)
	if len(list) != 2 {
		t.Fatalf("List = %d entries, want 2", len(list))
	}
	if list[0].ID != e2.ID {
		t.Errorf("List is not newest first: %+v", list)
	}
	if latest, ok := h.Latest(path); !ok || latest.Note != "second" {
		t.Errorf("Latest = %+v, %v", latest, ok)
	}

	// Restoring e1 puts v1 back and saves v2 first.
	time.Sleep(5 * time.Millisecond)
	if err := h.Restore(e1.ID); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "v1" {
		t.Fatalf("after restore = %q, want v1", data)
	}
	all := h.List(path)
	if len(all) != 3 {
		t.Fatalf("List after restore = %d entries, want 3 (restore saves first)", len(all))
	}
	if all[0].Note != "before restore" {
		t.Errorf("newest entry = %+v, want a before-restore copy", all[0])
	}

	// Restoring the newest again undoes the restore.
	if _, err := h.RestoreLatest(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "v2" {
		t.Errorf("after undoing the restore = %q, want v2", data)
	}

	// A capture of a file that did not exist removes it when restored.
	newPath := filepath.Join(t.TempDir(), "new.txt")
	e3, err := h.Capture(newPath, "", "new")
	if err != nil {
		t.Fatal(err)
	}
	if e3.Existed {
		t.Error("a missing file was recorded as existing")
	}
	os.WriteFile(newPath, []byte("created"), 0o644)
	if err := h.Restore(e3.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(newPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the new file still exists after restoring its absence: %v", err)
	}

	if err := h.Restore("../evil"); err == nil {
		t.Error("a bad saved-copy id was accepted")
	}
}

// TestUndoLastRestoresOneTurn checks /undo's bookkeeping: only the newest
// turn of the chat is restored, newest change first, so a file changed twice
// in one turn ends as it was before the turn, and a second undo goes back
// one turn.
func TestUndoLastRestoresOneTurn(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir)
	work := t.TempDir()
	a := filepath.Join(work, "a.txt")
	b := filepath.Join(work, "b.txt")
	if err := os.WriteFile(a, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Turn 1 of s1: a goes v1 -> v2.
	if _, err := h.CaptureTurn(a, "s1", 1, "write_file"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("v2"), 0o644)
	time.Sleep(5 * time.Millisecond)

	// Turn 2 of s1: a goes v2 -> v3 -> v4, and b is created.
	if _, err := h.CaptureTurn(a, "s1", 2, "write_file"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("v3"), 0o644)
	time.Sleep(5 * time.Millisecond)
	if _, err := h.CaptureTurn(a, "s1", 2, "edit_file"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("v4"), 0o644)
	time.Sleep(5 * time.Millisecond)
	if _, err := h.CaptureTurn(b, "s1", 2, "write_file"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(b, []byte("new"), 0o644)
	time.Sleep(5 * time.Millisecond)

	// Another chat's turn is not touched by s1's undo.
	if _, err := h.CaptureTurn(a, "s2", 1, "write_file"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("v5"), 0o644)

	res, ok, err := h.UndoLast("s1", work)
	if err != nil || !ok {
		t.Fatalf("UndoLast = %+v, %v, %v", res, ok, err)
	}
	if res.Turn != 2 || len(res.Restored) != 3 {
		t.Fatalf("UndoLast result = %+v, want turn 2 and 3 restores", res)
	}
	if data, _ := os.ReadFile(a); string(data) != "v2" {
		t.Fatalf("a after undoing turn 2 = %q, want v2", data)
	}
	if _, err := os.Stat(b); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("b still exists after undoing the turn that created it: %v", err)
	}

	// The next undo goes one turn further back.
	res, ok, err = h.UndoLast("s1", work)
	if err != nil || !ok || res.Turn != 1 {
		t.Fatalf("second UndoLast = %+v, %v, %v, want turn 1", res, ok, err)
	}
	if data, _ := os.ReadFile(a); string(data) != "v1" {
		t.Fatalf("a after undoing turn 1 = %q, want v1", data)
	}
	if _, ok, _ := h.UndoLast("s1", work); ok {
		t.Fatal("UndoLast found something to undo after all turns were undone")
	}
	if _, ok, _ := h.UndoLast("unknown", work); ok {
		t.Fatal("UndoLast found changes for an unknown session")
	}

	// The other chat's turn still restores its own copy.
	if _, ok, err := h.UndoLast("s2", work); err != nil || !ok {
		t.Fatalf("UndoLast(s2) = %v, %v", ok, err)
	}
	if data, _ := os.ReadFile(a); string(data) != "v4" {
		t.Fatalf("a after undoing s2's turn = %q, want the copy s2 saved (v4)", data)
	}
}

// rewriteEntryMeta changes one saved copy's meta.json the way yy would write
// it again: the edit is re-signed, so the path and workspace checks are what
// has to catch it.
func rewriteEntryMeta(t *testing.T, h *History, id string, edit func(*Entry)) {
	t.Helper()
	p := filepath.Join(h.Dir, id, "meta.json")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	edit(&e)
	if err := writeEntryMeta(filepath.Dir(p), e); err != nil {
		t.Fatal(err)
	}
}

// rewriteEntryMetaUnsigned edits meta.json without signing it, the way a
// shell rewriting ~/.yy/file-history could.
func rewriteEntryMetaUnsigned(t *testing.T, h *History, id string, edit func(map[string]any)) {
	t.Helper()
	p := filepath.Join(h.Dir, id, "meta.json")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestUndoLastRefusesPathOutsideWorkspace checks /undo refuses a saved copy
// whose meta.json path was rewritten to a file outside the chat's workspace:
// the outside file is untouched and nothing of the turn is restored.
func TestUndoLastRefusesPathOutsideWorkspace(t *testing.T) {
	h := NewHistory(t.TempDir())
	work := t.TempDir()
	outside := t.TempDir()
	a := filepath.Join(work, "a.txt")
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(a, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := h.CaptureTurn(a, "s1", 1, "write_file")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	rewriteEntryMeta(t, h, entry.ID, func(e *Entry) { e.Path = victim })

	res, ok, err := h.UndoLast("s1", work)
	if err == nil || !ok {
		t.Fatalf("UndoLast with a tampered path = %+v, %v, %v; want an error", res, ok, err)
	}
	if len(res.Restored) != 0 {
		t.Fatalf("tampered undo restored %v, want nothing", res.Restored)
	}
	if data, _ := os.ReadFile(victim); string(data) != "keep" {
		t.Fatalf("victim file = %q, want untouched", data)
	}
	if data, _ := os.ReadFile(a); string(data) != "v2" {
		t.Fatalf("workspace file = %q, want untouched", data)
	}
	if list := h.List(""); len(list) != 1 || list[0].Undone {
		t.Fatalf("saved copy = %+v, want left not undone", list)
	}
}

// TestUndoLastRefusesUnsignedMeta checks a saved copy whose meta.json was
// rewritten without yy's signature is neither restored nor listed, and the
// undo stops with an error instead of touching the file it names.
func TestUndoLastRefusesUnsignedMeta(t *testing.T) {
	h := NewHistory(t.TempDir())
	work := t.TempDir()
	outside := t.TempDir()
	a := filepath.Join(work, "a.txt")
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(a, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := h.CaptureTurn(a, "s1", 1, "write_file")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	rewriteEntryMetaUnsigned(t, h, entry.ID, func(m map[string]any) { m["path"] = victim })

	res, ok, err := h.UndoLast("s1", work)
	if err == nil || !ok {
		t.Fatalf("UndoLast with an unsigned meta = %+v, %v, %v; want an error", res, ok, err)
	}
	if len(res.Restored) != 0 {
		t.Fatalf("unsigned undo restored %v, want nothing", res.Restored)
	}
	if data, _ := os.ReadFile(victim); string(data) != "keep" {
		t.Fatalf("victim file = %q, want untouched", data)
	}
	if data, _ := os.ReadFile(a); string(data) != "v2" {
		t.Fatalf("workspace file = %q, want untouched", data)
	}
	if list := h.List(""); len(list) != 0 {
		t.Fatalf("unsigned saved copy listed: %+v", list)
	}
}

// TestUndoLastRefusesYYDataPath checks a workspace that is the home folder
// still cannot undo files under ~/.yy: config and credentials there are yy's
// own data, while the default workspace under ~/.yy/workspace stays ordinary.
func TestUndoLastRefusesYYDataPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	h := NewHistory(t.TempDir())
	cfg := filepath.Join(home, ".yy", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(`{"k":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.CaptureTurn(cfg, "s1", 1, "write_file"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(`{"k":"new"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := h.UndoLast("s1", home); err == nil || !ok {
		t.Fatalf("UndoLast of ~/.yy/config.json = %v, %v; want refused", ok, err)
	}
	if data, _ := os.ReadFile(cfg); string(data) != `{"k":"new"}` {
		t.Fatalf("~/.yy/config.json = %q, want untouched", data)
	}

	ws := filepath.Join(home, ".yy", "workspace")
	if err := os.MkdirAll(ws, 0o700); err != nil {
		t.Fatal(err)
	}
	wf := filepath.Join(ws, "a.txt")
	if err := os.WriteFile(wf, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.CaptureTurn(wf, "s2", 1, "write_file"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, []byte("v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := h.UndoLast("s2", ws); err != nil || !ok {
		t.Fatalf("UndoLast in the default workspace = %v, %v; want restored", ok, err)
	}
	if data, _ := os.ReadFile(wf); string(data) != "v1" {
		t.Fatalf("default workspace file = %q, want v1", data)
	}
}

// TestWorkspaceWriteRefusesJunctionEscape is the A3 regression: a directory
// junction inside the workspace pointing outside must refuse writes to both
// existing and new paths, and MkdirAll must not create a folder outside.
func TestWorkspaceWriteRefusesJunctionEscape(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("directory junctions are Windows-only")
	}
	base := t.TempDir()
	root := filepath.Join(base, "ws")
	outside := filepath.Join(base, "out")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	junc := filepath.Join(root, "junc")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junc, outside).CombinedOutput(); err != nil {
		t.Skipf("mklink /J unavailable: %v (%s)", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(junc) })
	w := Workspace{Root: root, Sandbox: sandbox.WorkspaceWrite}
	for _, p := range []string{
		filepath.Join("junc", "new.txt"),
		filepath.Join("junc", "sub", "new.txt"),
	} {
		if _, err := w.Write(p, "x"); err == nil {
			t.Errorf("Write(%q) through a junction to outside was allowed", p)
		}
	}
	for _, p := range []string{filepath.Join(outside, "new.txt"), filepath.Join(outside, "sub")} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("write through the junction created %s outside the workspace", p)
		}
	}
}

// TestUTF16Files covers the encoding Windows tools such as PowerShell's
// Out-File write: a UTF-16 file with a BOM reads as its text (no NUL bytes
// between characters) and an edit writes UTF-16 back.
func TestUTF16Files(t *testing.T) {
	utf16Bytes := func(s string, bigEndian bool) []byte {
		var b []byte
		if bigEndian {
			b = append(b, 0xFE, 0xFF)
		} else {
			b = append(b, 0xFF, 0xFE)
		}
		for _, u := range utf16.Encode([]rune(s)) {
			if bigEndian {
				b = append(b, byte(u>>8), byte(u))
			} else {
				b = append(b, byte(u), byte(u>>8))
			}
		}
		return b
	}

	for _, tc := range []struct {
		name      string
		bigEndian bool
	}{
		{"utf-16le", false},
		{"utf-16be", true},
	} {
		t.Run(tc.name+" reads as text", func(t *testing.T) {
			w, _, root := testWorkspace(t)
			path := filepath.Join(root, "guide.html")
			if err := os.WriteFile(path, utf16Bytes("<title>yy 能力地图</title>\n", tc.bigEndian), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := w.Read("guide.html", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "<title>yy 能力地图</title>") {
				t.Errorf("output = %q, want decoded text", out)
			}
			if strings.ContainsRune(out, '\x00') || strings.ContainsRune(out, utf8.RuneError) {
				t.Errorf("output = %q, want no NUL or U+FFFD", out)
			}
		})

		t.Run(tc.name+" edit keeps encoding", func(t *testing.T) {
			w, _, root := testWorkspace(t)
			path := filepath.Join(root, "guide.html")
			os.WriteFile(path, utf16Bytes("标题：旧\n", tc.bigEndian), 0o644)
			if _, err := w.Edit("guide.html", "旧", "新", false); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			want := utf16Bytes("标题：新\n", tc.bigEndian)
			if !bytes.Equal(data, want) {
				t.Errorf("file = % x, want UTF-16 % x", data, want)
			}
		})
	}

	t.Run("odd byte count is refused", func(t *testing.T) {
		w, _, root := testWorkspace(t)
		os.WriteFile(filepath.Join(root, "bad.txt"), []byte{0xFF, 0xFE, 0x41}, 0o644)
		if _, err := w.Read("bad.txt", 0, 0); err == nil || !strings.Contains(err.Error(), "odd number of bytes") {
			t.Errorf("error = %v, want odd byte count refusal", err)
		}
	})
}
