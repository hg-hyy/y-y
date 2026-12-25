package app

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"yy/internal/transcript"
)

// TestSummaryEditSaveRefusesWhenDiskWriteFails proves a failed transcript.json
// write keeps the editor open with an error and leaves both memory and disk on
// the old summary, so a restart never silently discards a "saved" edit.
func TestSummaryEditSaveRefusesWhenDiskWriteFails(t *testing.T) {
	a, _, st, _ := appWithSummary(t)
	a.openSummaryEdit()
	se := a.summaryEditUI()
	if !se.open.Peek() {
		t.Fatal("editor did not open")
	}
	diskBefore, err := os.ReadFile(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(st.Path(), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(st.Path(), 0o600) })

	se.text.Set(summaryEditNewBody)
	a.saveSummaryEdit()
	if !se.open.Peek() || se.err.Peek() == "" {
		t.Fatalf("failed save closed dialog or showed no error: open=%v err=%q", se.open.Peek(), se.err.Peek())
	}
	diskAfter, err := os.ReadFile(st.Path())
	if err != nil || !bytes.Equal(diskBefore, diskAfter) {
		t.Fatalf("disk changed after failed save: err=%v equal=%v", err, bytes.Equal(diskBefore, diskAfter))
	}
	if strings.Contains(st.ItemsCopy()[0].String(), summaryEditNewBody) {
		t.Fatal("in-memory summary changed after failed save")
	}
	reopened, err := transcript.Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reopened.ItemsCopy()[0].String(), summaryEditOldBody) {
		t.Fatal("reopened transcript lost the original summary")
	}
}
