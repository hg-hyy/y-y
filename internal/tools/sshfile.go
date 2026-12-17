// The ssh_file tool: reads, writes or lists one file on a remote host over
// SFTP, on the same connection rules as the ssh tool (keys or ssh-agent only,
// host key checked against ~/.ssh/known_hosts). Every call opens its own
// connection and closes it when done. Remote paths are not covered by the
// local sandbox, per-turn snapshots, /undo or the red-line checks: the tool
// only offers read, write and list, never delete, rename, mkdir or chmod.
// A write goes to a temporary file beside the target and is renamed over it,
// and a target that is a symbolic link is refused instead of followed.
package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const (
	// sftpReadBytes is how many bytes ssh_file reads at most per call; the
	// text is then cut to ReadLimitRunes characters (8000, as read_file).
	sftpReadBytes = 32 * 1024
	// sftpWriteMax is the largest content op=write accepts (1 MiB). Bigger
	// content is refused, never truncated.
	sftpWriteMax = 1 << 20
	// sftpListMax is how many entries op=list shows; the rest is counted.
	sftpListMax = 200
	// sshFileTimeout bounds one whole ssh_file call, dial included.
	sshFileTimeout = 60 * time.Second
)

// RunSSHFile reads, writes or lists one remote path over SFTP.
func RunSSHFile(ctx context.Context, in SSHFileInput) (string, error) {
	op := strings.ToLower(strings.TrimSpace(in.Op))
	switch op {
	case "read", "write", "list":
	case "":
		return "", errors.New("op is empty: use read, write or list")
	default:
		return "", fmt.Errorf("unknown op %q: use read, write or list", in.Op)
	}
	path := strings.TrimSpace(in.Path)
	if path == "" {
		return "", errors.New("path is empty")
	}
	if strings.ContainsRune(path, 0) {
		return "", errors.New("path contains a NUL byte")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return "", errors.New("remote paths do not expand ~: use an absolute path like /home/me/file, or a path relative to the login folder like .ssh/config")
	}
	if op == "read" && in.Offset < 0 {
		return "", errors.New("offset must be 0 or more")
	}
	if op == "write" {
		if in.Content == "" {
			return "", errors.New("op=write needs content: the text to write is empty or missing")
		}
		if len(in.Content) > sftpWriteMax {
			return "", fmt.Errorf("content is %d bytes, over the %d byte (1 MiB) limit; split it into smaller files", len(in.Content), sftpWriteMax)
		}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	target, err := resolveSSH(in.Host, 0, in.IdentityFile)
	if err != nil {
		return "", err
	}
	callCtx, cancel := context.WithTimeout(ctx, sshFileTimeout)
	defer cancel()
	client, err := dialSSH(callCtx, target)
	if err != nil {
		if callCtx.Err() != nil {
			return "", sshFileCtxErr(callCtx)
		}
		return "", err
	}
	defer client.Close()

	// SFTP calls take no context, so the operation (including the SFTP
	// handshake) runs in a goroutine and a timeout or cancellation closes
	// the SSH connection to unblock it.
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		sc, err := sftp.NewClient(client)
		if err != nil {
			done <- result{err: fmt.Errorf("ssh %s@%s: sftp is not available: %v", target.user, sshAddr(target), err)}
			return
		}
		var out string
		switch op {
		case "read":
			out, err = sftpRead(sc, path, in.Offset)
		case "write":
			out, err = sftpWrite(sc, path, in.Content)
		default:
			out, err = sftpList(sc, path)
		}
		_ = sc.Close()
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		return r.out, r.err
	case <-callCtx.Done():
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		return "", sshFileCtxErr(callCtx)
	}
}

// sshFileCtxErr turns a finished call context into the error the model sees.
func sshFileCtxErr(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("ssh_file timed out waiting for the remote host")
	}
	return ctx.Err()
}

// sftpRead shows at most sftpReadBytes from offset, cut to ReadLimitRunes
// characters on a UTF-8 boundary.
func sftpRead(sc *sftp.Client, path string, offset int) (string, error) {
	f, err := sc.Open(path)
	if err != nil {
		return "", sftpOpError("read", path, err)
	}
	defer f.Close()
	size := int64(-1)
	if info, statErr := f.Stat(); statErr == nil {
		if info.IsDir() {
			return "", fmt.Errorf("read %s: it is a directory, not a file; use op=list", path)
		}
		size = info.Size()
	}
	if size >= 0 && int64(offset) >= size && offset > 0 {
		return "", fmt.Errorf("offset=%d is past the end of %s (%d bytes); nothing left to read", offset, path, size)
	}
	buf := make([]byte, sftpReadBytes)
	n, err := f.ReadAt(buf, int64(offset))
	if err != nil && !errors.Is(err, io.EOF) {
		return "", sftpOpError("read", path, err)
	}
	text, consumed := truncateUTF8(buf[:n], ReadLimitRunes)
	next := offset + consumed
	truncated := (size >= 0 && int64(next) < size) || (size < 0 && n == len(buf))

	var b strings.Builder
	switch {
	case offset > 0 && size >= 0:
		fmt.Fprintf(&b, "[%s] (from byte %d of %d):\n", path, offset, size)
	case offset > 0:
		fmt.Fprintf(&b, "[%s] (from byte %d):\n", path, offset)
	case size >= 0:
		fmt.Fprintf(&b, "[%s] (%d bytes):\n", path, size)
	default:
		fmt.Fprintf(&b, "[%s]:\n", path)
	}
	b.WriteString(text)
	if truncated {
		if size >= 0 {
			fmt.Fprintf(&b, "\n\n…(partial: %d of %d bytes shown; call ssh_file with op=read and offset=%d to continue)", consumed, size, next)
		} else {
			fmt.Fprintf(&b, "\n\n…(partial; call ssh_file with op=read and offset=%d to continue)", next)
		}
	}
	return b.String(), nil
}

// truncateUTF8 returns the longest prefix of data with at most max runes,
// dropping a trailing partial rune cut by the read limit, and how many bytes
// it spans. Bytes that are not valid UTF-8 in the middle decode as U+FFFD so
// the offset always advances.
func truncateUTF8(data []byte, max int) (string, int) {
	var b strings.Builder
	count, i := 0, 0
	for i < len(data) && count < max {
		r, size := utf8.DecodeRune(data[i:])
		if size == 1 && r == utf8.RuneError && !utf8.FullRune(data[i:]) {
			break
		}
		b.WriteRune(r)
		i += size
		count++
	}
	return b.String(), i
}

// sftpWrite replaces path with content and reports how many bytes were
// written. The content is written to a temporary file in the same folder and
// renamed over the target, and a target that is a symbolic link is refused.
func sftpWrite(sc *sftp.Client, path, content string) (string, error) {
	info, err := sc.Lstat(path)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("write %s: refusing to write through a symbolic link", path)
		}
		if info.IsDir() {
			return "", fmt.Errorf("write %s: it is a directory", path)
		}
	case !sftpNotFound(err):
		return "", sftpOpError("write", path, err)
	}
	tmp := fmt.Sprintf("%s.yy-tmp-%d-%d", path, os.Getpid(), time.Now().UnixNano())
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", sftpOpError("write", path, err)
	}
	n, werr := f.Write([]byte(content))
	if werr == nil && n != len(content) {
		werr = io.ErrShortWrite
	}
	if werr == nil {
		_ = f.Sync()
	}
	cerr := f.Close()
	if werr != nil {
		_ = sc.Remove(tmp)
		return "", sftpOpError("write", path, werr)
	}
	if cerr != nil {
		_ = sc.Remove(tmp)
		return "", sftpOpError("write", path, cerr)
	}
	if err := sftpReplace(sc, tmp, path); err != nil {
		_ = sc.Remove(tmp)
		return "", sftpOpError("write", path, err)
	}
	return fmt.Sprintf("wrote %d bytes to %s", n, path), nil
}

// sftpReplace renames tmp over path. The OpenSSH posix-rename extension
// replaces an existing target atomically; without it the old file is removed
// only after the new content is fully on disk.
func sftpReplace(sc *sftp.Client, tmp, path string) error {
	if _, ok := sc.HasExtension("posix-rename@openssh.com"); ok {
		return sc.PosixRename(tmp, path)
	}
	if _, err := sc.Lstat(path); err == nil {
		if err := sc.Remove(path); err != nil {
			return err
		}
	}
	return sc.Rename(tmp, path)
}

// sftpNotFound reports whether err says the remote path does not exist.
func sftpNotFound(err error) bool {
	var st *sftp.StatusError
	if errors.As(err, &st) {
		return st.FxCode() == sftp.ErrSSHFxNoSuchFile
	}
	return errors.Is(err, os.ErrNotExist)
}

// sftpList lists a folder sorted by name, at most sftpListMax entries.
func sftpList(sc *sftp.Client, path string) (string, error) {
	entries, err := sc.ReadDir(path)
	if err != nil {
		return "", sftpOpError("list", path, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	total := len(entries)
	shown := entries
	if len(shown) > sftpListMax {
		shown = shown[:sftpListMax]
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "[%s] (%d entries):\n", path, total)
	if total > 0 {
		tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		for _, e := range shown {
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\n", e.Name(), e.Size(), e.Mode().String(), e.ModTime().Format("2006-01-02 15:04"))
		}
		_ = tw.Flush()
	}
	if total > len(shown) {
		fmt.Fprintf(&b, "…(%d more entries not shown; list a subfolder to see the rest)\n", total-len(shown))
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// sftpOpError maps SFTP status errors to readable text.
func sftpOpError(op, path string, err error) error {
	var st *sftp.StatusError
	if errors.As(err, &st) {
		switch st.FxCode() {
		case sftp.ErrSSHFxNoSuchFile:
			return fmt.Errorf("%s %s: no such file or directory", op, path)
		case sftp.ErrSSHFxPermissionDenied:
			return fmt.Errorf("%s %s: permission denied", op, path)
		case sftp.ErrSSHFxOpUnsupported:
			return fmt.Errorf("%s %s: the server does not support this operation", op, path)
		}
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%s %s: no such file or directory", op, path)
	case errors.Is(err, os.ErrPermission):
		return fmt.Errorf("%s %s: permission denied", op, path)
	}
	return fmt.Errorf("%s %s: %v", op, path, err)
}
