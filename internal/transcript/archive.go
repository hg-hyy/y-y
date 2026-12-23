package transcript

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// ArchiveFile is the chat's compaction archive: one JSON line per message
// that compaction removed from transcript.json, so old turns stay
// searchable after the window no longer shows them.
const ArchiveFile = "transcript.archive.jsonl"

// ArchiveEntry is one archived message with the turn number it had when it
// was archived.
type ArchiveEntry struct {
	Turn    int              `json:"turn"`
	Hash    string           `json:"hash"`
	Message *message.Message `json:"message"`
}

// ArchivePath is the archive file of the chat in dir.
func ArchivePath(dir string) string {
	return filepath.Join(dir, ArchiveFile)
}

// ArchiveItems appends the messages that are about to be dropped from the
// transcript to the chat's archive, each with its turn number from turns
// (same length as items). A message already archived (same JSON hash) is
// skipped, so compacting twice never duplicates history. It returns how
// many entries were added.
func ArchiveItems(dir string, items []*message.Message, turns []int) (int, error) {
	if dir == "" || len(items) == 0 {
		return 0, nil
	}
	seen := map[string]bool{}
	if existing, err := ReadArchive(dir); err == nil {
		for _, e := range existing {
			if e.Hash != "" {
				seen[e.Hash] = true
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	var b strings.Builder
	added := 0
	for i, m := range items {
		if m == nil {
			continue
		}
		raw, err := json.Marshal(m)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(raw)
		h := hex.EncodeToString(sum[:])
		if seen[h] {
			continue
		}
		seen[h] = true
		turn := 1
		if i < len(turns) && turns[i] > 0 {
			turn = turns[i]
		}
		line, err := json.Marshal(ArchiveEntry{Turn: turn, Hash: h, Message: m})
		if err != nil {
			continue
		}
		b.Write(line)
		b.WriteByte('\n')
		added++
	}
	if added == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(ArchivePath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	if _, err := f.WriteString(b.String()); err != nil {
		_ = f.Close()
		return 0, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return 0, err
	}
	return added, f.Close()
}

// ReadArchive reads the chat's archive. A missing archive is fs.ErrNotExist;
// a malformed line is skipped so one bad entry does not hide the rest.
func ReadArchive(dir string) ([]ArchiveEntry, error) {
	f, err := os.Open(ArchivePath(dir))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []ArchiveEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e ArchiveEntry
		if json.Unmarshal([]byte(line), &e) != nil || e.Message == nil {
			continue
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	return out, nil
}
