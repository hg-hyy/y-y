package sandbox

import (
	"errors"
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
