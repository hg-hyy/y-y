package approval

import (
	"os"
	"path/filepath"
	"testing"
)

// TestImpactOfFileCalls checks the impact of the file tools: a write to a
// path that does not exist is a create, a write to an existing one is an
// overwrite, and a relative path resolves against the workspace root.
func TestImpactOfFileCalls(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "old.txt")
	if err := os.WriteFile(existing, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	create := Call{Name: "write_file", Arguments: `{"path":"sub/new.txt","content":"hi"}`}
	im := create.Impact(root)
	if im.Kind != ImpactCreate || im.Target != "new.txt" || im.Exists {
		t.Fatalf("new file impact = %+v, want create new.txt", im)
	}
	wantPath := filepath.Join(root, "sub", "new.txt")
	if im.Path != wantPath || im.Folder != filepath.Dir(wantPath) {
		t.Fatalf("new file path = %q folder %q, want %q", im.Path, im.Folder, wantPath)
	}

	over := Call{Name: "write_file", Arguments: `{"path":"old.txt","content":"hi"}`}
	im = over.Impact(root)
	if im.Kind != ImpactOverwrite || !im.Exists || im.Path != existing {
		t.Fatalf("existing file impact = %+v, want overwrite %s", im, existing)
	}

	edit := Call{Name: "edit_file", Arguments: `{"path":"old.txt"}`}
	if im := edit.Impact(root); im.Kind != ImpactEdit || im.Target != "old.txt" {
		t.Fatalf("edit impact = %+v", im)
	}
	read := Call{Name: "read_file", Arguments: `{"path":"old.txt"}`}
	if im := read.Impact(root); im.Kind != ImpactRead {
		t.Fatalf("read impact = %+v", im)
	}
}

// TestImpactOfOtherCalls checks commands, addresses and searches carry the
// target and folder a person needs to judge them.
func TestImpactOfOtherCalls(t *testing.T) {
	root := t.TempDir()
	cmd := Call{Name: "bash", Arguments: `{"command":"echo hi"}`}
	im := cmd.Impact(root)
	if im.Kind != ImpactCommand || im.Target != "echo hi" || im.Folder != root {
		t.Fatalf("bash impact = %+v, want command echo hi in %s", im, root)
	}
	fetch := Call{Name: "fetch_url", Arguments: `{"url":"https://example.com/a?b=1"}`}
	im = fetch.Impact(root)
	if im.Kind != ImpactFetch || im.Target != "example.com" || im.Path != "https://example.com/a?b=1" {
		t.Fatalf("fetch impact = %+v", im)
	}
	search := Call{Name: "web_search", Arguments: `{"query":"go layout"}`}
	if im := search.Impact(root); im.Kind != ImpactSearch || im.Target != "go layout" {
		t.Fatalf("search impact = %+v", im)
	}
	other := Call{Name: "mcp__s__echo", Arguments: `{"x":1}`}
	if im := other.Impact(root); im.Kind != ImpactOther {
		t.Fatalf("mcp impact = %+v, want other", im)
	}
}
