package app

import (
	"context"
	"strings"
	"testing"

	"yy/internal/approval"
)

// TestUnsafeDangerousCommandIsNoted checks that unsafe mode still runs a
// dangerous command without asking, but says so under the call's step, so
// the chat never shows a security-attribute change as an ordinary step.
func TestUnsafeDangerousCommandIsNoted(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{Approval: "auto"})
	a.setUnsafe(true)
	var notes []string
	rc := &runContext{
		onStep: func(string, string, string, string) {},
		onNote: func(_, note string) { notes = append(notes, note) },
	}
	ctx := context.WithValue(context.Background(), runKey{}, rc)
	danger := approval.Call{CallID: "c1", Name: "bash", Arguments: `{"command":"icacls C:\\x /setintegritylevel Medium"}`}
	a.toolInvoked(ctx, danger)
	if len(notes) != 1 || !strings.Contains(notes[0], "Unsafe mode ran this dangerous command") {
		t.Fatalf("notes = %q, want one unsafe warning under the step", notes)
	}
	// An ordinary command in unsafe stays unmarked.
	notes = nil
	a.toolInvoked(ctx, approval.Call{CallID: "c2", Name: "bash", Arguments: `{"command":"ls -la"}`})
	if len(notes) != 0 {
		t.Fatalf("ordinary command noted %q, want no note", notes)
	}
	// Outside unsafe the call reaches the dialog instead of running unmarked.
	a.setUnsafe(false)
	notes = nil
	danger.CallID = "c3"
	a.toolInvoked(ctx, danger)
	if len(notes) != 0 {
		t.Fatalf("auto-mode call noted %q, want no note (it asks first)", notes)
	}
}
