package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestCheckpointRoundTrip checks a checkpoint saves atomically, loads back
// with its prompt and partial text, and is removed without error when gone.
func TestCheckpointRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if cp, err := LoadCheckpoint(dir); err != nil || cp != nil {
		t.Fatalf("missing checkpoint = %+v, %v; want nil, nil", cp, err)
	}
	at := time.Unix(9000, 0).UTC()
	if err := SaveCheckpoint(dir, &Checkpoint{Turn: 4, Prompt: "fix the bug", Text: "half an answer", ToolCalls: 2, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CheckpointPath(dir) + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp checkpoint left behind: %v", err)
	}
	cp, err := LoadCheckpoint(dir)
	if err != nil || cp == nil {
		t.Fatalf("LoadCheckpoint = %+v, %v", cp, err)
	}
	if cp.Turn != 4 || cp.Prompt != "fix the bug" || cp.Text != "half an answer" || cp.ToolCalls != 2 || !cp.UpdatedAt.Equal(at) {
		t.Fatalf("checkpoint = %+v", cp)
	}
	if err := RemoveCheckpoint(dir); err != nil {
		t.Fatal(err)
	}
	if cp, err := LoadCheckpoint(dir); err != nil || cp != nil {
		t.Fatalf("after remove = %+v, %v; want nil, nil", cp, err)
	}
	if err := RemoveCheckpoint(dir); err != nil {
		t.Fatalf("removing a missing checkpoint: %v", err)
	}
}

// TestCheckpointSurvivesCorruptFile checks a damaged checkpoint is reported
// and a fresh save replaces it.
func TestCheckpointSurvivesCorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, checkpointFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCheckpoint(dir); err == nil {
		t.Fatal("LoadCheckpoint accepted a corrupt file")
	}
	if err := SaveCheckpoint(dir, &Checkpoint{Turn: 1, Prompt: "again"}); err != nil {
		t.Fatal(err)
	}
	cp, err := LoadCheckpoint(dir)
	if err != nil || cp == nil || cp.Prompt != "again" || cp.UpdatedAt.IsZero() {
		t.Fatalf("rebuilt checkpoint = %+v, %v", cp, err)
	}
}
