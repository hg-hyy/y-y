package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeBenchTranscript writes one transcript with turns user/assistant pairs
// and returns its session folder.
func writeBenchTranscript(b *testing.B, turns int) string {
	b.Helper()
	dir := b.TempDir()
	var sb strings.Builder
	sb.WriteString(`{"items":[`)
	text := strings.Repeat("lorem ipsum dolor sit amet consectetur adipiscing elit ", 6)
	for turn := 1; turn <= turns; turn++ {
		if turn > 1 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"role":"user","contents":[{"type":"text","text":"question %d %s"}]},`, turn, text)
		fmt.Fprintf(&sb, `{"role":"assistant","id":"%d","contents":[{"type":"text","text":"answer %d %s"}]}`, turn, turn, text)
	}
	sb.WriteString(`]}`)
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte(sb.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	return dir
}

// BenchmarkReadItems measures the read-only transcript load used by chat
// search (JSON parse only, no repair or writes).
func BenchmarkReadItems(b *testing.B) {
	dir := writeBenchTranscript(b, 100)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := ReadItems(dir)
		if err != nil {
			b.Fatal(err)
		}
		if len(items) == 0 {
			b.Fatal("no items read")
		}
	}
}
