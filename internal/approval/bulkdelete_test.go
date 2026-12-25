package approval

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/policy"
)

// TestBulkDeleteAsks checks a shell command that deletes many files asks even
// in auto mode, a small delete stays allowed, and unsafe mode still allows
// (the red lines are checked before this rule).
func TestBulkDeleteAsks(t *testing.T) {
	f := newCapsFixture(t)
	build := filepath.Join(f.root, "build")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if err := os.WriteFile(filepath.Join(build, fmt.Sprintf("f%02d.o", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := `{"command":"rm -rf build"}`
	if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Allow {
		t.Fatalf("small delete in auto = %v (%s), want allow", d.Verdict, d.Reason)
	}
	for i := 10; i < 60; i++ {
		if err := os.WriteFile(filepath.Join(build, fmt.Sprintf("f%02d.o", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := DecideCall(Auto, "bash", args, f.ws)
	if d.Verdict != Ask {
		t.Fatalf("bulk delete in auto = %v (%s), want ask", d.Verdict, d.Reason)
	}
	if !strings.Contains(d.Reason, fmt.Sprintf("at least %d files", policy.BulkDeleteThreshold)) || !strings.Contains(d.Reason, "/undo") {
		t.Fatalf("bulk delete reason = %q, want the threshold and the undo hint", d.Reason)
	}
	if d := DecideCall(Unsafe, "bash", args, f.ws); d.Verdict != Allow {
		t.Fatalf("bulk delete in unsafe = %v (%s), want allow", d.Verdict, d.Reason)
	}
	// A command that deletes nothing stays allowed.
	if d := DecideCall(Auto, "bash", `{"command":"ls build"}`, f.ws); d.Verdict != Allow {
		t.Fatalf("listing in auto = %v (%s), want allow", d.Verdict, d.Reason)
	}
}
