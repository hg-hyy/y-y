// File helpers for the transcript store: reading the transcript JSON,
// fingerprinting it and writing files atomically with a flush to disk.
package transcript

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// parseItems reads a transcript file: {"items": [ {...}, ... ]} or a bare list
// of message objects.
func parseItems(raw []byte) ([]*message.Message, error) {
	bad := errors.New(`expected {"items": [ {...}, ... ]}`)
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, bad
	}
	list := trimmed
	if trimmed[0] == '{' {
		var wrapper struct {
			Items json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil || wrapper.Items == nil {
			return nil, bad
		}
		list = bytes.TrimSpace(wrapper.Items)
	} else if trimmed[0] != '[' {
		return nil, bad
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(list, &raws); err != nil {
		return nil, bad
	}
	for _, r := range raws {
		t := bytes.TrimSpace(r)
		if len(t) == 0 || t[0] != '{' {
			return nil, bad
		}
	}
	var items []*message.Message
	if err := json.Unmarshal(list, &items); err != nil {
		return nil, bad
	}
	for _, it := range items {
		if it == nil {
			return nil, bad
		}
	}
	return items, nil
}

// ReadItems reads dir's transcript.json as it is, without repairing or
// writing anything: a missing or unreadable file is an error. It is the
// read-only counterpart of Open, for scanning chats (chat search).
func ReadItems(dir string) ([]*message.Message, error) {
	raw, err := os.ReadFile(filepath.Join(dir, transcriptFile))
	if err != nil {
		return nil, err
	}
	return parseItems(raw)
}

func hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	// Flush the data before the rename: without it a power cut can leave the
	// new name pointing at an empty or half-written file.
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir flushes the directory entry after a rename so the new name is not
// lost on a power cut. Best effort: some file systems refuse to sync a folder.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

func commas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
