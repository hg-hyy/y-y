package transcript

import "testing"

// TestFeedbackKeptBesideTranscript checks a turn's rating is written to
// feedback.json, read back, replaced and cleared, and that a turn without a
// rating reads as "".
func TestFeedbackKeptBesideTranscript(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Feedback(1); got != "" {
		t.Fatalf("Feedback before any rating = %q, want empty", got)
	}
	st.SaveFeedback(1, "up")
	st.SaveFeedback(2, "down")
	if got := st.Feedback(1); got != "up" {
		t.Fatalf("Feedback(1) = %q, want up", got)
	}
	if got := st.Feedback(2); got != "down" {
		t.Fatalf("Feedback(2) = %q, want down", got)
	}
	st.SaveFeedback(1, "down")
	if got := st.Feedback(1); got != "down" {
		t.Fatalf("Feedback(1) after change = %q, want down", got)
	}
	st.SaveFeedback(1, "")
	if got := st.Feedback(1); got != "" {
		t.Fatalf("Feedback(1) after clearing = %q, want empty", got)
	}
	if got := st.Feedback(2); got != "down" {
		t.Fatalf("clearing turn 1 changed turn 2: %q", got)
	}
	// A bad value clears rather than storing nonsense.
	st.SaveFeedback(2, "maybe")
	if got := st.Feedback(2); got != "" {
		t.Fatalf("Feedback after an invalid value = %q, want empty", got)
	}
	// Zero and negative turns are ignored.
	st.SaveFeedback(0, "up")
	if got := st.Feedback(0); got != "" {
		t.Fatalf("Feedback(0) = %q, want empty", got)
	}
}
