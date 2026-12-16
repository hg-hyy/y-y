// Outputs: the complete output of a long shell command is written under the
// chat's own folder (sessions/<id>/outputs/), while the model only sees the
// capped view. Names are plain so the person can open the file from the path
// the tool result prints.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		applog.Printf("could not create the outputs folder: %v", err)
		return "", ""
	}
	name := fmt.Sprintf("%s-turn-%04d-%d.txt", kind, rc.turn, time.Now().UnixNano())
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
	if err := os.WriteFile(path, data, 0o600); err != nil {
		applog.Printf("could not save the full output: %v", err)
		return "", ""
	}
	return path, note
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
