package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh/knownhosts"
)

// sftpHost is the user@host:port argument for the test SSH server.
func sftpHost(s *testSSHServer) string {
	return "alice@" + s.addr
}

func TestSSHFileListWriteReadRoundTrip(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	dir := t.TempDir()
	slash := filepath.ToSlash(dir)

	// write creates the file and reports the byte count.
	out, err := RunSSHFile(context.Background(), SSHFileInput{
		Host: sftpHost(srv), Op: "write", Path: slash + "/b.txt", Content: "second file",
	})
	if err != nil {
		t.Fatalf("write b.txt: %v", err)
	}
	if want := "wrote 11 bytes to " + slash + "/b.txt"; out != want {
		t.Fatalf("write output = %q, want %q", out, want)
	}
	if _, err := RunSSHFile(context.Background(), SSHFileInput{
		Host: sftpHost(srv), Op: "write", Path: slash + "/a.txt", Content: "hello world",
	}); err != nil {
		t.Fatalf("write a.txt: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "b.txt")); err != nil || string(got) != "second file" {
		t.Fatalf("b.txt on disk = %q (err %v)", got, err)
	}

	// list is sorted by name and reports the folder's entry count.
	list, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "list", Path: slash})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	head := fmt.Sprintf("[%s] (3 entries):\n", slash)
	if !strings.HasPrefix(list, head) {
		t.Fatalf("list = %q, want prefix %q", list, head)
	}
	body := strings.TrimPrefix(list, head)
	lines := strings.Split(body, "\n")
	if len(lines) != 3 {
		t.Fatalf("list lines = %d, want 3:\n%s", len(lines), list)
	}
	wantNames := []string{"a.txt", "b.txt", "sub"}
	for i, line := range lines {
		if !strings.HasPrefix(line, wantNames[i]) {
			t.Errorf("line %d = %q, want it to start with %q", i, line, wantNames[i])
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			t.Errorf("line %d = %q, want name, size, mode and mtime columns", i, line)
		}
	}
	// a.txt is 11 bytes, b.txt is 11 bytes too; check the size column of a.txt.
	if !strings.Contains(lines[0], "11") {
		t.Errorf("a.txt line = %q, want its 11 byte size", lines[0])
	}

	// read returns the header and the full text.
	read, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: slash + "/a.txt"})
	if err != nil {
		t.Fatalf("read a.txt: %v", err)
	}
	if want := "[" + slash + "/a.txt] (11 bytes):\nhello world"; read != want {
		t.Fatalf("read = %q, want %q", read, want)
	}

	// write overwrites an existing file.
	if _, err := RunSSHFile(context.Background(), SSHFileInput{
		Host: sftpHost(srv), Op: "write", Path: slash + "/a.txt", Content: "replaced",
	}); err != nil {
		t.Fatalf("overwrite a.txt: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(got) != "replaced" {
		t.Fatalf("a.txt on disk = %q (err %v), want replaced", got, err)
	}
}

func TestSSHFileReadOffsetAndCharLimit(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	dir := t.TempDir()

	// 9000 ASCII characters: first read shows 8000 and points at offset 8000.
	ascii := strings.Repeat("a", 9000)
	asciiPath := filepath.ToSlash(dir) + "/ascii.txt"
	if err := os.WriteFile(filepath.Join(dir, "ascii.txt"), []byte(ascii), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: asciiPath})
	if err != nil {
		t.Fatalf("read ascii: %v", err)
	}
	head := "[" + asciiPath + "] (9000 bytes):\n"
	if !strings.HasPrefix(out, head) {
		t.Fatalf("read = %q, want prefix %q", out[:60], head)
	}
	rest := strings.TrimPrefix(out, head)
	body, note, _ := strings.Cut(rest, "\n\n…(")
	if len(body) != 8000 || body != strings.Repeat("a", 8000) {
		t.Fatalf("first read body = %d chars, want 8000", len(body))
	}
	if !strings.Contains(note, "8000 of 9000 bytes shown") || !strings.Contains(note, "offset=8000") {
		t.Fatalf("partial note = %q, want it to mention 8000 of 9000 and offset=8000", note)
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: asciiPath, Offset: 8000})
	if err != nil {
		t.Fatalf("read ascii offset: %v", err)
	}
	wantHead := "[" + asciiPath + "] (from byte 8000 of 9000):\n"
	if out != wantHead+strings.Repeat("a", 1000) {
		t.Fatalf("offset read = %q, want header %q plus the last 1000 chars", out, wantHead)
	}

	// 9000 three-byte runes: the cut lands on a rune boundary and the
	// reported offset continues at the next rune.
	wide := strings.Repeat("中", 9000)
	widePath := filepath.ToSlash(dir) + "/wide.txt"
	if err := os.WriteFile(filepath.Join(dir, "wide.txt"), []byte(wide), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: widePath})
	if err != nil {
		t.Fatalf("read wide: %v", err)
	}
	wideHead := "[" + widePath + "] (27000 bytes):\n"
	if !strings.HasPrefix(out, wideHead) {
		t.Fatalf("wide read = %q, want prefix %q", out[:60], wideHead)
	}
	wideBody, wideNote, _ := strings.Cut(strings.TrimPrefix(out, wideHead), "\n\n…(")
	if wideBody != strings.Repeat("中", 8000) {
		t.Fatalf("wide body = %d runes, want 8000 whole runes", len([]rune(wideBody)))
	}
	if !strings.Contains(wideNote, "offset=24000") {
		t.Fatalf("wide note = %q, want offset=24000", wideNote)
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: widePath, Offset: 24000})
	if err != nil {
		t.Fatalf("read wide offset: %v", err)
	}
	if !strings.HasSuffix(out, "\n"+strings.Repeat("中", 1000)) {
		t.Fatalf("wide offset read did not return the last 1000 runes")
	}

	// A file longer than the 32 KiB read buffer (12000 three-byte runes):
	// the second read continues at the byte offset the first one reports.
	huge := strings.Repeat("中", 12000)
	hugePath := filepath.ToSlash(dir) + "/huge.txt"
	if err := os.WriteFile(filepath.Join(dir, "huge.txt"), []byte(huge), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: hugePath})
	if err != nil {
		t.Fatalf("read huge: %v", err)
	}
	if !strings.Contains(out, "24000 of 36000 bytes shown") || !strings.Contains(out, "offset=24000") {
		t.Fatalf("huge note = %q, want 24000 of 36000 bytes and offset=24000", out[len(out)-120:])
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: hugePath, Offset: 24000})
	if err != nil {
		t.Fatalf("read huge offset: %v", err)
	}
	if !strings.HasSuffix(out, "\n"+strings.Repeat("中", 12000-8000)) {
		t.Fatalf("huge offset read did not return the remaining %d runes", 12000-8000)
	}

	// An invalid UTF-8 byte in the middle decodes as U+FFFD and the read
	// still makes progress instead of stopping there.
	badPath := filepath.ToSlash(dir) + "/bad.bin"
	if err := os.WriteFile(filepath.Join(dir, "bad.bin"), []byte("hi\xffthere"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: badPath})
	if err != nil {
		t.Fatalf("read bad.bin: %v", err)
	}
	if want := "[" + badPath + "] (8 bytes):\nhi\uFFFDthere"; out != want {
		t.Fatalf("bad.bin read = %q, want %q", out, want)
	}
}

func TestSSHFileWriteRejectsOverLimit(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	dir := t.TempDir()
	path := filepath.ToSlash(dir) + "/big.txt"
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	tooBig := strings.Repeat("x", sftpWriteMax+1)
	_, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "write", Path: path, Content: tooBig})
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("err = %v, want the 1 MiB limit error", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "big.txt")); err != nil || string(got) != "keep" {
		t.Fatalf("big.txt = %q (err %v), want it unchanged", got, err)
	}
	// Exactly 1 MiB is accepted.
	if _, err := RunSSHFile(context.Background(), SSHFileInput{
		Host: sftpHost(srv), Op: "write", Path: path, Content: strings.Repeat("x", sftpWriteMax),
	}); err != nil {
		t.Fatalf("write at the limit: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "big.txt")); err != nil || info.Size() != sftpWriteMax {
		t.Fatalf("big.txt size = %v (err %v), want %d", info, err, sftpWriteMax)
	}
}

func TestSSHFileListTruncatesAt200(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	dir := t.TempDir()
	for i := 0; i < 205; i++ {
		name := fmt.Sprintf("f%03d.txt", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	slash := filepath.ToSlash(dir)
	out, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "list", Path: slash})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.HasPrefix(out, fmt.Sprintf("[%s] (205 entries):\n", slash)) {
		t.Fatalf("list header = %q, want 205 entries", out[:80])
	}
	if !strings.Contains(out, "f199.txt") {
		t.Fatal("list should include f199.txt as the 200th entry")
	}
	if strings.Contains(out, "f200.txt") {
		t.Fatal("list should stop after 200 entries")
	}
	if !strings.Contains(out, "5 more entries not shown") {
		t.Fatalf("list tail = %q, want a 5 more entries note", out[len(out)-100:])
	}
}

func TestSSHFileValidation(t *testing.T) {
	cases := []struct {
		name string
		in   SSHFileInput
		want string
	}{
		{"empty op", SSHFileInput{Host: "alice@example.com", Path: "/etc/hosts"}, "op is empty"},
		{"bad op", SSHFileInput{Host: "alice@example.com", Op: "remove", Path: "/etc/hosts"}, "unknown op"},
		{"empty path", SSHFileInput{Host: "alice@example.com", Op: "read"}, "path is empty"},
		{"nul path", SSHFileInput{Host: "alice@example.com", Op: "read", Path: "/tmp/a\x00b"}, "NUL"},
		{"tilde path", SSHFileInput{Host: "alice@example.com", Op: "read", Path: "~/notes.txt"}, "do not expand ~"},
		{"missing content", SSHFileInput{Host: "alice@example.com", Op: "write", Path: "/tmp/a.txt"}, "needs content"},
		{"negative offset", SSHFileInput{Host: "alice@example.com", Op: "read", Path: "/tmp/a.txt", Offset: -1}, "offset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := RunSSHFile(context.Background(), tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestSSHFileRefusesUntrustedHost(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	home := writeTestSSHHome(t, srv)
	other := newTestSSHServer(t, "alice")
	line := knownhosts.Line([]string{knownhosts.Normalize(srv.addr)}, other.hostSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.ToSlash(t.TempDir())
	_, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "list", Path: dir})
	if err == nil || !strings.Contains(err.Error(), "host key check failed") {
		t.Fatalf("err = %v, want a host key failure", err)
	}
	if err := os.Remove(filepath.Join(home, ".ssh", "known_hosts")); err != nil {
		t.Fatal(err)
	}
	_, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "list", Path: dir})
	if err == nil || !strings.Contains(err.Error(), "known_hosts") {
		t.Fatalf("err = %v, want a missing known_hosts hint", err)
	}
}

func TestSSHFileNoSuchFile(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	missing := filepath.ToSlash(filepath.Join(t.TempDir(), "nope.txt"))
	_, err := RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "read", Path: missing})
	if err == nil || !strings.Contains(err.Error(), "no such file or directory") {
		t.Fatalf("err = %v, want a no such file error", err)
	}
	_, err = RunSSHFile(context.Background(), SSHFileInput{Host: sftpHost(srv), Op: "list", Path: missing + "/sub"})
	if err == nil || !strings.Contains(err.Error(), "no such file or directory") {
		t.Fatalf("list err = %v, want a no such file error", err)
	}
}

func TestSSHFileTimeoutAndCancel(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	srv.stallSFTP = true
	writeTestSSHHome(t, srv)
	dir := filepath.ToSlash(t.TempDir())

	// A deadline that expires while the SFTP handshake is stalled.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := RunSSHFile(ctx, SSHFileInput{Host: sftpHost(srv), Op: "list", Path: dir})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want a timeout error", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("the timeout took %s, want about 300ms", elapsed)
	}

	// Cancelling the call returns the context error.
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel2()
	}()
	_, err = RunSSHFile(ctx2, SSHFileInput{Host: sftpHost(srv), Op: "list", Path: dir})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}

	// A cancelled context before dialing also returns context.Canceled.
	ctx3, cancel3 := context.WithCancel(context.Background())
	cancel3()
	_, err = RunSSHFile(ctx3, SSHFileInput{Host: sftpHost(srv), Op: "list", Path: dir})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// TestSSHFileWriteAtomicAndRefusesSymlink checks a write leaves no temporary
// file behind and refuses to follow a symbolic link at the target path.
func TestSSHFileWriteAtomicAndRefusesSymlink(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	dir := t.TempDir()
	slash := filepath.ToSlash(dir)
	target := slash + "/a.txt"
	for _, text := range []string{"one", "two"} {
		if _, err := RunSSHFile(context.Background(), SSHFileInput{
			Host: sftpHost(srv), Op: "write", Path: target, Content: text,
		}); err != nil {
			t.Fatalf("write %q: %v", text, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(got) != "two" {
		t.Fatalf("a.txt = %q (%v), want two", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".yy-tmp-") {
			t.Fatalf("write left temporary file %q behind", e.Name())
		}
	}

	realPath := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(realPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.txt")
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Skipf("file symlinks are not available on this machine: %v", err)
	}
	_, err = RunSSHFile(context.Background(), SSHFileInput{
		Host: sftpHost(srv), Op: "write", Path: slash + "/link.txt", Content: "evil",
	})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("write through symlink err = %v, want a symbolic link refusal", err)
	}
	if got, err := os.ReadFile(realPath); err != nil || string(got) != "keep" {
		t.Fatalf("symlink target = %q (%v), want keep", got, err)
	}
}
