package shown

import (
	"strings"
	"testing"
)

// TestShownFiltersCompactionContext pins the single filter every display
// exit uses: a summary is never shown, and its archive pointer is dropped
// whether it is closed, truncated or repeated.
func TestShownFiltersCompactionContext(t *testing.T) {
	summary := SummaryTag + "\n## Goal\nsecret plan\n\n<" + ArchiveTag + ">\n- /tmp/archive.md\n</" + ArchiveTag + ">"
	if !IsSummary(summary) || !IsSummary("  "+SummaryTag+"\n## Goal") {
		t.Fatal("summary not recognized")
	}
	if IsSummary("normal reply") || IsSummary("") {
		t.Fatal("normal text taken for a summary")
	}
	if got := AssistantText(summary); got != "" {
		t.Fatalf("summary shown as %q", got)
	}
	if got := AssistantText("  \n"); got != "" {
		t.Fatalf("empty text shown as %q", got)
	}
	withArchive := "done\n\n<" + ArchiveTag + ">\nOlder messages removed from this chat are archived at:\n- /tmp/a.md\n</" + ArchiveTag + ">"
	if got := AssistantText(withArchive); got != "done" {
		t.Fatalf("closed archive block kept: %q", got)
	}
	truncated := "done\n\n<" + ArchiveTag + ">\nOlder messages removed…[4000 characters omitted]…"
	if got := AssistantText(truncated); got != "done" {
		t.Fatalf("truncated archive block kept: %q", got)
	}
	twice := "a<" + ArchiveTag + ">x</" + ArchiveTag + ">b<" + ArchiveTag + ">y</" + ArchiveTag + ">c"
	if got := StripArchive(twice); got != "abc" {
		t.Fatalf("repeated archive blocks = %q", got)
	}
	if got := AssistantText("plain reply\nsecond line"); got != "plain reply\nsecond line" {
		t.Fatalf("plain reply changed: %q", got)
	}
	if strings.Contains(AssistantText(withArchive), ArchiveTag) {
		t.Fatal("archive tag survived AssistantText")
	}
}

// TestShownFiltersFollowUps pins the follow-up block filter: the marker and
// the suggested steps after it never show as reply text, at most three
// steps are kept, and a reply without the marker is unchanged.
func TestShownFiltersFollowUps(t *testing.T) {
	reply := "Here is the fix.\n\n" + FollowUpMarker + "\n- Run the tests\n- Commit the change\n- Push the branch\n- A fourth one\n"
	clean, items := SplitFollowUps(reply)
	if clean != "Here is the fix." {
		t.Fatalf("clean text = %q", clean)
	}
	if len(items) != FollowUpMax || items[0] != "Run the tests" || items[2] != "Push the branch" {
		t.Fatalf("items = %q", items)
	}
	if got := StripFollowUps(reply); got != "Here is the fix." {
		t.Fatalf("StripFollowUps = %q", got)
	}
	if got := AssistantText(reply); got != "Here is the fix." {
		t.Fatalf("AssistantText kept the follow-up block: %q", got)
	}
	plain := "No suggestions here."
	if got, items := SplitFollowUps(plain); got != plain || items != nil {
		t.Fatalf("a reply without the marker changed: %q %q", got, items)
	}
	if got := AssistantText(plain); got != plain {
		t.Fatalf("AssistantText changed a plain reply: %q", got)
	}
	onlyMarker := FollowUpMarker + "\n- Run the tests"
	if got := AssistantText(onlyMarker); got != "" {
		t.Fatalf("a reply of only the follow-up block shown as %q", got)
	}
}
