package policy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDeleteTargets checks the paths a delete command names are read from rm,
// PowerShell Remove-Item and find -delete, and that a command that deletes
// nothing has none.
func TestDeleteTargets(t *testing.T) {
	cases := []struct {
		command string
		want    []string
	}{
		{"rm -rf build", []string{"build"}},
		{"rm -f a.txt b.txt", []string{"a.txt", "b.txt"}},
		{"Remove-Item -Recurse -Force .\\build", []string{".\\build"}},
		{"if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }", nil},
		{"Remove-Item -Recurse -Force $HOME\\build", []string{"$HOME\\build"}},
		{"del /q old.log", []string{"old.log"}},
		{"find . -name '*.tmp' -delete", []string{"."}},
		{"echo hi", nil},
		{"go test ./...", nil},
	}
	for _, tc := range cases {
		args := `{"command":` + quoteJSON(tc.command) + `}`
		got := DeleteTargets("bash", args)
		if len(got) != len(tc.want) {
			t.Fatalf("DeleteTargets(%q) = %v, want %v", tc.command, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("DeleteTargets(%q) = %v, want %v", tc.command, got, tc.want)
			}
		}
	}
	if got := DeleteTargets("read_file", `{"path":"a.txt"}`); got != nil {
		t.Fatalf("a read tool has delete targets: %v", got)
	}
}

// quoteJSON quotes a command for a JSON argument string.
func quoteJSON(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// TestBulkDeleteFiles checks the count follows folders and wildcards, stops at
// the threshold, and ignores flags, variables and missing paths.
func TestBulkDeleteFiles(t *testing.T) {
	root := t.TempDir()
	build := filepath.Join(root, "build")
	if err := os.MkdirAll(filepath.Join(build, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.o", "b.o", filepath.Join("sub", "c.o")} {
		if err := os.WriteFile(filepath.Join(build, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		command string
		want    int
	}{
		{"rm -rf build", 3},
		{"rm -rf ./build/sub", 1},
		{"rm -f build/*.o", 2},
		{"rm -f missing.txt", 0},
		{"rm -rf $DIR/build", 0},
		{"del /q build/a.o", 1},
		{"echo hi", 0},
	}
	for _, tc := range cases {
		got := BulkDeleteFiles("bash", `{"command":`+quoteJSON(tc.command)+`}`, root)
		if got != tc.want {
			t.Fatalf("BulkDeleteFiles(%q) = %d, want %d", tc.command, got, tc.want)
		}
	}
	// A folder with more files than the threshold counts as the threshold.
	big := filepath.Join(root, "big")
	if err := os.MkdirAll(big, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < BulkDeleteThreshold+10; i++ {
		name := filepath.Join(big, fmt.Sprintf("f%02d.o", i))
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := BulkDeleteFiles("bash", `{"command":"rm -rf big"}`, root); got != BulkDeleteThreshold {
		t.Fatalf("BulkDeleteFiles over the threshold = %d, want %d", got, BulkDeleteThreshold)
	}
	if got := DeleteTargetFiles("big", root, 3); got != 3 {
		t.Fatalf("DeleteTargetFiles with limit 3 = %d, want 3", got)
	}
}
