// Outputs: the complete output of a long shell command is written under the
// chat's own folder (sessions/<id>/outputs/), while the model only sees the
// capped view. Names are plain so the person can open the file from the path
// the tool result prints.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"yy/internal/applog"
	"yy/internal/transcript"
)

const (
	// outputFileMaxBytes is the most one saved output may hold unchanged;
	// larger outputs keep their first and last outputFileKeepBytes bytes.
	outputFileMaxBytes  = 4 << 20
	outputFileKeepBytes = 2 << 20
)

// outputDirMaxBytes bounds what one chat's outputs folder holds. When a new
// output would go over it, the oldest saved outputs are removed first; an
// output that cannot fit even in an empty folder is not written. A variable
// so tests can lower it.
var outputDirMaxBytes = int64(32 << 20)

// saveOutputFile writes content under the chat's outputs folder and returns
// its path and a note for the tool result. It returns "" when there is no
// chat folder to write to; a failed write is logged and skipped, never fails
// the tool.
func (a *app) saveOutputFile(ctx context.Context, kind, content string) (string, string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return "", ""
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil {
		return "", ""
	}
	outDir := filepath.Join(dir, "outputs")
	name := fmt.Sprintf("%s-turn-%04d-%d.txt", kind, rc.turn, time.Now().UnixNano())
	return writeOutputFile(outDir, name, content)
}

// writeOutputFile writes one saved output under outDir: the folder stays
// under its quota (the oldest outputs go first), and a file larger than
// outputFileMaxBytes keeps only its first and last outputFileKeepBytes
// bytes. It returns the path and a note for the tool result, or "" when the
// write could not be made.
func writeOutputFile(outDir, name, content string) (string, string) {
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		applog.Printf("could not create the outputs folder: %v", err)
		return "", ""
	}
	path := filepath.Join(outDir, name)
	data := []byte(content)
	note := ""
	if len(data) > outputFileMaxBytes {
		head := append([]byte(nil), data[:outputFileKeepBytes]...)
		tail := append([]byte(nil), data[len(data)-outputFileKeepBytes:]...)
		head = trimTailRune(head)
		tail = trimHeadRune(tail)
		omitted := len(data) - len(head) - len(tail)
		if omitted < 0 {
			omitted = 0
		}
		kept := fmt.Sprintf("\n…[%d bytes omitted; only the first %d and the last %d bytes were kept]…\n",
			omitted, len(head), len(tail))
		joined := make([]byte, 0, len(head)+len(kept)+len(tail))
		joined = append(joined, head...)
		joined = append(joined, kept...)
		joined = append(joined, tail...)
		data = joined
		note = " (the file keeps only the first and last 2 MB of a larger output)"
	}
	if err := makeOutputRoom(outDir, int64(len(data))); err != nil {
		applog.Printf("could not make room for the full output: %v", err)
		return "", ""
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		applog.Printf("could not save the full output: %v", err)
		return "", ""
	}
	return path, note
}

// savePrunedOutput writes the complete text of a tool result the prune layer
// shortened to <chat>/outputs/pruned-<callID>.txt and returns the path, or ""
// when it could not be written. It lets a pruned result be read back after
// the transcript no longer holds the full text.
func savePrunedOutput(dir, callID, content string) string {
	if dir == "" || strings.TrimSpace(callID) == "" {
		return ""
	}
	path, _ := writeOutputFile(filepath.Join(dir, "outputs"), "pruned-"+outputKind(callID)+".txt", content)
	return path
}

// makeOutputRoom keeps a chat's outputs folder under outputDirMaxBytes by
// removing the oldest saved outputs until need more bytes fit. A new output
// that cannot fit even in an empty folder is refused.
func makeOutputRoom(dir string, need int64) error {
	if need > outputDirMaxBytes {
		return fmt.Errorf("the output is %d bytes, over the %d byte folder limit", need, outputDirMaxBytes)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type saved struct {
		name string
		size int64
		mod  time.Time
	}
	var files []saved
	var total int64
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		files = append(files, saved{name: de.Name(), size: info.Size(), mod: info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.Before(files[j].mod)
		}
		return files[i].name < files[j].name
	})
	for _, f := range files {
		if total+need <= outputDirMaxBytes {
			break
		}
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil && !os.IsNotExist(err) {
			return err
		}
		total -= f.size
	}
	if total+need > outputDirMaxBytes {
		return errors.New("no room left in the outputs folder")
	}
	return nil
}

// outputKind makes a tool or server name safe for an output file name.
func outputKind(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "mcp"
	}
	return out
}

// trimTailRune drops a partial trailing UTF-8 character (at most 3 bytes),
// keeping text cut at a byte offset valid.
func trimTailRune(b []byte) []byte {
	for i := 1; i <= 4 && i < len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			return b[:len(b)-i]
		}
	}
	return b
}

// trimHeadRune drops a partial leading UTF-8 continuation (at most 3 bytes).
func trimHeadRune(b []byte) []byte {
	for i := 0; i < 4 && i < len(b); i++ {
		if utf8.RuneStart(b[i]) {
			return b[i:]
		}
	}
	return b
}
