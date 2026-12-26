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
	if linkDirAs(t, "symlink", target, dst) {
		return true
	}
	return linkDirAs(t, "junction", target, dst)
}

// linkDirAs makes one specific kind of directory link ("symlink" or
// "junction") so tests can assert both branches instead of whichever the
// machine happens to allow first.
func linkDirAs(t *testing.T, kind, target, dst string) bool {
	t.Helper()
	switch kind {
	case "symlink":
		if err := os.Symlink(target, dst); err != nil {
			t.Logf("symlink %s -> %s unavailable: %v", dst, target, err)
			return false
		}
	case "junction":
		if runtime.GOOS != "windows" {
			return false
		}
		cmd := exec.Command("cmd", "/c", "mklink", "/J", dst, target)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Logf("mklink /J %s -> %s failed: %v (%s)", dst, target, err, out)
			return false
		}
	default:
		return false
	}
	t.Cleanup(func() { _ = os.Remove(dst) })
	return true
}

func TestResolveDeniesLinkEscape(t *testing.T) {
	for _, kind := range []string{"symlink", "junction"} {
		t.Run(kind, func(t *testing.T) {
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
			if !linkDirAs(t, kind, outside, link) {
				t.Skipf("%s directory links are not available on this machine", kind)
			}
			g := Guard{Mode: WorkspaceWrite, Root: root}

			// Reading or overwriting a file through a link to outside is denied.
			for _, p := range []string{filepath.Join("link", "key.txt"), filepath.Join("link", "new", "file.txt"), filepath.Join("link", "sub", "new", "file.txt")} {
				if _, err := g.CheckWrite(p); err == nil {
					t.Errorf("CheckWrite(%q) through a %s to outside was allowed", p, kind)
				} else {
					var denied *Denied
					if !errors.As(err, &denied) {
						t.Errorf("CheckWrite(%q) error = %T (%v), want *Denied", p, err, err)
					}
				}
				if _, err := g.CheckRead(p); err == nil {
					t.Errorf("CheckRead(%q) through a %s to outside was allowed", p, kind)
				}
			}
			// A link that stays inside the workspace is allowed, and so is a new file
			// under a real folder inside it.
			if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
				t.Fatal(err)
			}
			if !linkDirAs(t, kind, filepath.Join(root, "real"), filepath.Join(root, "inner")) {
				t.Skipf("%s directory links are not available on this machine", kind)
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
		})
	}
}

// TestCheckWriteRefusesYYDataInEveryMode locks the file-layer rule: no tool
// writes yy's own config, hooks, approvals, auth or session files, whatever
// the sandbox mode; the workspace, per-chat workspaces and worktrees folders
// stay writable.
func TestCheckWriteRefusesYYDataInEveryMode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	yy := filepath.Join(home, ".yy")
	for _, d := range []string{filepath.Join(yy, "workspace"), filepath.Join(yy, "chatspace"), filepath.Join(yy, "workspaces"), filepath.Join(yy, "worktrees"), filepath.Join(yy, "sessions", "s1")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	owned := []string{
		filepath.Join(yy, "config.json"),
		filepath.Join(yy, "hooks.json"),
		filepath.Join(yy, "approvals.json"),
		filepath.Join(yy, "auth.json"),
		filepath.Join(yy, "sessions", "s1", "meta.json"),
	}
	for _, mode := range []Mode{Off, WorkspaceWrite, DangerFullAccess} {
		g := Guard{Mode: mode, Root: root}
		for _, p := range owned {
			_, err := g.CheckWrite(p)
			if err == nil {
				t.Errorf("mode %s: CheckWrite(%q) was allowed, want a refusal", mode, p)
				continue
			}
			// With workspace_write and a workspace elsewhere the ordinary
			// boundary already refuses it; the other modes must refuse it as
			// yy's own data.
			var prot *Protected
			if mode != WorkspaceWrite && !errors.As(err, &prot) {
				t.Errorf("mode %s: CheckWrite(%q) error = %T (%v), want *Protected", mode, p, err, err)
			}
		}
		// A relative path resolved under ~/.yy itself is caught too.
		g = Guard{Mode: mode, Root: yy}
		if _, err := g.CheckWrite("hooks.json"); err == nil {
			t.Errorf("mode %s: relative CheckWrite(hooks.json) under ~/.yy was allowed", mode)
		}
		// Reading the same files is refused by the floor path rules in every
		// mode: config.json and auth.json hold the person's keys.
		if _, err := g.CheckRead(filepath.Join(yy, "config.json")); err == nil {
			t.Errorf("mode %s: CheckRead(config.json) was allowed, want a floor refusal", mode)
		}
	}
	// The workspace, per-chat workspaces and worktrees folders under ~/.yy
	// stay writable.
	for _, mode := range []Mode{Off, DangerFullAccess} {
		g := Guard{Mode: mode, Root: root}
		for _, p := range []string{
			filepath.Join(yy, "workspace", "notes.txt"),
			filepath.Join(yy, "chatspace", "2026-01-01-chat-abcdef", "a.txt"),
			filepath.Join(yy, "workspaces", "2026-01-01-chat-abcdef", "a.txt"),
			filepath.Join(yy, "worktrees", "c1", "a.txt"),
		} {
			if _, err := g.CheckWrite(p); err != nil {
				t.Errorf("mode %s: CheckWrite(%q) failed: %v", mode, p, err)
			}
		}
	}
	ws := Guard{Mode: WorkspaceWrite, Root: filepath.Join(yy, "workspace")}
	if _, err := ws.CheckWrite("notes.txt"); err != nil {
		t.Errorf("write inside the default workspace was denied: %v", err)
	}
	chatWS := Guard{Mode: WorkspaceWrite, Root: filepath.Join(yy, "chatspace", "2026-01-01-chat-abcdef")}
	if _, err := chatWS.CheckWrite("index.html"); err != nil {
		t.Errorf("write inside a per-chat chatspace folder was denied: %v", err)
	}
	legacyWS := Guard{Mode: WorkspaceWrite, Root: filepath.Join(yy, "workspaces", "2026-01-01-chat-abcdef")}
	if _, err := legacyWS.CheckWrite("index.html"); err != nil {
		t.Errorf("write inside a legacy per-chat workspaces folder was denied: %v", err)
	}
}

// TestCheckWriteRefusesLinkToYYData checks that a link or junction pointing at
// ~/.yy cannot be used as a second name for writing its files, even with the
// sandbox off.
func TestCheckWriteRefusesLinkToYYData(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	yy := filepath.Join(home, ".yy")
	if err := os.MkdirAll(filepath.Join(yy, "workspace"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yy, "hooks.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	alias := filepath.Join(root, "yy2")
	if !linkDir(t, yy, alias) {
		t.Skip("directory links are not available on this machine")
	}
	g := Guard{Mode: DangerFullAccess, Root: root}
	if _, err := g.CheckWrite(filepath.Join(alias, "hooks.json")); err == nil {
		t.Fatal("write through a link to ~/.yy was allowed")
	} else {
		var prot *Protected
		if !errors.As(err, &prot) {
			t.Fatalf("error = %T (%v), want *Protected", err, err)
		}
	}
	if _, err := g.CheckWrite(filepath.Join(alias, "workspace", "ok.txt")); err != nil {
		t.Errorf("write to ~/.yy/workspace through a link was denied: %v", err)
	}
}

// TestOpenWriteUsesOneCheckedHandle covers the write path: a new file is
// created and written through the checked handle, an existing file is opened
// without truncation and positioned at its start, create=false never makes a
// missing file, and paths outside the workspace are refused before opening.
func TestOpenWriteUsesOneCheckedHandle(t *testing.T) {
	root := t.TempDir()
	g := Guard{Mode: WorkspaceWrite, Root: root}

	fresh := filepath.Join(root, "fresh.txt")
	f, err := g.OpenWrite(fresh, 0o644, true)
	if err != nil {
		t.Fatalf("OpenWrite(new) = %v", err)
	}
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(fresh)
	if err != nil || string(got) != "hello" {
		t.Fatalf("new file = %q, %v; want hello", got, err)
	}

	f, err = g.OpenWrite(fresh, 0o644, false)
	if err != nil {
		t.Fatalf("OpenWrite(existing) = %v", err)
	}
	if _, err := f.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(fresh)
	if err != nil || string(got) != "hillo" {
		t.Fatalf("existing file = %q, %v; want hillo (no truncation)", got, err)
	}

	missing := filepath.Join(root, "missing.txt")
	if _, err := g.OpenWrite(missing, 0o644, false); err == nil {
		t.Fatal("OpenWrite(create=false) created a missing file")
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file was created: %v", err)
	}

	outside := filepath.Join(filepath.Dir(root), "outside-openwrite.txt")
	if _, err := g.OpenWrite(outside, 0o644, true); err == nil {
		t.Fatal("OpenWrite outside the workspace was allowed")
	}
	if _, err := os.Stat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside file was created: %v", err)
	}
}
