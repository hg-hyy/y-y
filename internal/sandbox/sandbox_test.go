package sandbox

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseMode(t *testing.T) {
	cases := []struct {
		in   string
		want Mode
	}{
		{"", WorkspaceWrite},
		{"workspace_write", WorkspaceWrite},
		{"workspace-write", WorkspaceWrite},
		{"off", Off},
		{"none", Off},
		{"danger_full_access", DangerFullAccess},
		{"danger-full-access", DangerFullAccess},
		{"DANGER", DangerFullAccess},
		{"what", WorkspaceWrite},
	}
	for _, tc := range cases {
		if got := ParseMode(tc.in); got != tc.want {
			t.Errorf("ParseMode(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if WorkspaceWrite.String() != "workspace_write" || Off.String() != "off" || DangerFullAccess.String() != "danger_full_access" {
		t.Errorf("mode spellings changed: %q %q %q", WorkspaceWrite, Off, DangerFullAccess)
	}
	if got := ParseMode(WorkspaceWrite.String()); got != WorkspaceWrite {
		t.Errorf("round trip of %q = %v", WorkspaceWrite.String(), got)
	}
}

func TestResolveTable(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "elsewhere", "x.txt")
	absInside := filepath.Join(root, "sub", "a.txt")
	escape := filepath.Join("..", "..", "Windows", "System32", "x.dll")
	type testCase struct {
		name    string
		mode    Mode
		path    string
		want    string
		wantErr bool
		plain   bool // an ordinary error, not a sandbox denial
	}
	cases := []testCase{
		{name: "relative inside", mode: WorkspaceWrite, path: "a.txt", want: filepath.Join(root, "a.txt")},
		{name: "nested relative", mode: WorkspaceWrite, path: filepath.Join("notes", "a.md"), want: filepath.Join(root, "notes", "a.md")},
		{name: "parent that stays inside", mode: WorkspaceWrite, path: filepath.Join("sub", "..", "a.txt"), want: filepath.Join(root, "a.txt")},
		{name: "traversal escapes", mode: WorkspaceWrite, path: escape, wantErr: true},
		{name: "absolute inside", mode: WorkspaceWrite, path: absInside, want: absInside},
		{name: "absolute outside", mode: WorkspaceWrite, path: outside, wantErr: true},
		{name: "empty path", mode: WorkspaceWrite, path: "   ", wantErr: true, plain: true},
		{name: "off allows escape", mode: Off, path: escape, want: filepath.Clean(filepath.Join(root, escape))},
		{name: "danger allows absolute outside", mode: DangerFullAccess, path: outside, want: filepath.Clean(outside)},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, testCase{name: "windows style traversal", mode: WorkspaceWrite, path: `..\..\Windows\System32\x.dll`, wantErr: true})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := Guard{Mode: tc.mode, Root: root}
			got, err := g.CheckWrite(tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("CheckWrite(%q) = %q, want an error", tc.path, got)
				}
				if tc.plain {
					return
				}
				var denied *Denied
				if !errors.As(err, &denied) {
					t.Fatalf("error = %T (%v), want *Denied", err, err)
				}
				if !strings.Contains(err.Error(), "outside the workspace") {
					t.Errorf("error text = %q, want it to say the path is outside the workspace", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("CheckWrite(%q) failed: %v", tc.path, err)
			}
			if got != tc.want {
				t.Errorf("CheckWrite(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestCheckReadUsesTheSameBoundary(t *testing.T) {
	root := t.TempDir()
	g := Guard{Mode: WorkspaceWrite, Root: root}
	if _, err := g.CheckRead("notes.md"); err != nil {
		t.Fatalf("CheckRead inside: %v", err)
	}
	if _, err := g.CheckRead(filepath.Join("..", "..", "etc", "passwd")); err == nil {
		t.Fatal("CheckRead outside the workspace was allowed")
	}
}

// linkDir makes dst a directory link to target: a junction on Windows (which
// needs no elevation) and a symlink elsewhere. It reports whether the link
// could be made, so a machine that forbids links skips the escape test
// instead of failing on setup.
func linkDir(t *testing.T, target, dst string) bool {
	t.Helper()
	if err := os.Symlink(target, dst); err == nil {
		return true
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "mklink", "/J", dst, target)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Cleanup(func() { _ = os.Remove(dst) })
			return true
		} else {
			t.Logf("mklink /J failed: %v (%s)", err, out)
		}
	}
	return false
}

func TestResolveDeniesLinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "ws")
	outside := filepath.Join(base, "secret")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "key.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if !linkDir(t, outside, link) {
		t.Skip("directory links are not available on this machine")
	}
	g := Guard{Mode: WorkspaceWrite, Root: root}

	// Reading or overwriting a file through a link to outside is denied.
	for _, p := range []string{filepath.Join("link", "key.txt"), filepath.Join("link", "new", "file.txt")} {
		if _, err := g.CheckWrite(p); err == nil {
			t.Errorf("CheckWrite(%q) through a link to outside was allowed", p)
		} else {
			var denied *Denied
			if !errors.As(err, &denied) {
				t.Errorf("CheckWrite(%q) error = %T (%v), want *Denied", p, err, err)
			}
		}
		if _, err := g.CheckRead(p); err == nil {
			t.Errorf("CheckRead(%q) through a link to outside was allowed", p)
		}
	}
	// A link that stays inside the workspace is allowed, and so is a new file
	// under a real folder inside it.
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !linkDir(t, filepath.Join(root, "real"), filepath.Join(root, "inner")) {
		t.Skip("directory links are not available on this machine")
	}
	if _, err := g.CheckWrite(filepath.Join("inner", "a.txt")); err != nil {
		t.Errorf("link staying inside the workspace was denied: %v", err)
	}
	if _, err := g.CheckWrite(filepath.Join("real", "new", "a.txt")); err != nil {
		t.Errorf("new file under a real folder was denied: %v", err)
	}
	// A dangling file symlink pointing outside is still an escape.
	dangling := filepath.Join(root, "dangling.txt")
	if err := os.Symlink(filepath.Join(outside, "planted.txt"), dangling); err == nil {
		if _, err := g.CheckWrite("dangling.txt"); err == nil {
			t.Error("write through a dangling symlink to outside was allowed")
		}
	}
}
