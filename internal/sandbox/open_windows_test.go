//go:build windows

package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func openRawForTest(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatalf("CreateFile(%s): %v", path, err)
	}
	return h
}

// TestCheckHandleRefusesOutsideAndReparse checks the handle-based check: a
// handle to a file outside the workspace is denied, and so is a handle to a
// symlink or junction opened as a reparse point instead of its target.
func TestCheckHandleRefusesOutsideAndReparse(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "out.txt")
	inside := filepath.Join(root, "in.txt")
	for _, p := range []string{outside, inside} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	g := Guard{Mode: WorkspaceWrite, Root: root}
	h := openRawForTest(t, inside)
	if err := g.checkHandle(inside, h); err != nil {
		t.Errorf("checkHandle inside = %v, want allowed", err)
	}
	_ = windows.CloseHandle(h)

	h = openRawForTest(t, outside)
	err := g.checkHandle(outside, h)
	_ = windows.CloseHandle(h)
	if err == nil {
		t.Fatal("checkHandle accepted a handle outside the workspace")
	}
	var denied *Denied
	if !errors.As(err, &denied) {
		t.Fatalf("checkHandle outside error = %T (%v), want *Denied", err, err)
	}

	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("file symlinks are not available on this machine: %v", err)
	}
	h = openRawForTest(t, link)
	err = g.checkHandle(link, h)
	_ = windows.CloseHandle(h)
	if err == nil {
		t.Fatal("checkHandle accepted a reparse point")
	}
}
