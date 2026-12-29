package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/transcript"
)

// summaryChat writes one chat folder with meta and a transcript.json whose
// items are the given JSON message objects.
func summaryChat(t *testing.T, root, id, title string, items ...string) Info {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 20, 1, 0, 0, time.Local)
	meta := transcript.Meta{Title: title, Turn: len(items), UpdatedAt: now}
	if err := transcript.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	body := `{"items":[` + strings.Join(items, ",") + `]}`
	if err := os.WriteFile(filepath.Join(dir, "transcript.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return Info{ID: id, Dir: dir, Meta: meta}
}

func userMsg(text string) string {
	return `{"role":"user","contents":[{"type":"text","text":` + quoteJSON(text) + `}]}`
}

func assistantMsg(text string) string {
	return `{"role":"assistant","id":"a","contents":[{"type":"text","text":` + quoteJSON(text) + `}]}`
}

func quoteJSON(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestSummarizePreviewAndFailedTurns checks the summary a list row adds: the
// preview is the newest visible user text with the <context> block, expanded
// file blocks and harness notes stripped, a chat without visible user text
// falls back to the last assistant reply, and failed-turn harness notes are
// counted and never shown as the preview.
func TestSummarizePreviewAndFailedTurns(t *testing.T) {
	root := t.TempDir()
	info := summaryChat(t, root, "s1", "修复登录",
		userMsg("<context>big private context</context>\n修复登录接口 504\n\nFile `notes.txt`:\n```txt\nsecret file body\n```\n\n[yy] The person sent notes."),
		assistantMsg("先看接口日志"),
		userMsg("[harness] turn 1 | context 10 tokens"),
		userMsg(transcript.FailedTurnMarker+" The messages above are kept."),
	)
	got := Summarize(info.Dir)
	if got.Preview != "修复登录接口 504" {
		t.Fatalf("preview = %q, want the last visible user text without context or file blocks", got.Preview)
	}
	if got.FailedTurns != 1 {
		t.Fatalf("failed turns = %d, want 1", got.FailedTurns)
	}

	// A chat with no visible user text falls back to the last assistant reply.
	assistantOnly := summaryChat(t, root, "s2", "回复", assistantMsg("第一段回复"), assistantMsg("最后一段回复"))
	if got := Summarize(assistantOnly.Dir); got.Preview != "最后一段回复" || got.FailedTurns != 0 {
		t.Fatalf("assistant fallback = %+v, want 最后一段回复 with 0 failed", got)
	}

	// An empty or missing transcript yields no preview and no failures.
	empty := summaryChat(t, root, "s3", "空")
	if got := Summarize(empty.Dir); got.Preview != "" || got.FailedTurns != 0 {
		t.Fatalf("empty chat summary = %+v, want zero", got)
	}
	if got := Summarize(filepath.Join(root, "missing")); got.Preview != "" || got.FailedTurns != 0 {
		t.Fatalf("missing chat summary = %+v, want zero", got)
	}
}

// TestSummarizeCleansAndTruncates checks the one-line cleaning: newlines,
// tabs and control characters collapse to single spaces, and a long preview
// is cut at the display-column bound with an ellipsis so a card never wraps.
func TestSummarizeCleansAndTruncates(t *testing.T) {
	root := t.TempDir()
	info := summaryChat(t, root, "s1", "t",
		userMsg("第一行\n第二行\t第三列\x00\x07结束"))
	if got := Summarize(info.Dir).Preview; got != "第一行 第二行 第三列 结束" {
		t.Fatalf("cleaned preview = %q", got)
	}
	long := strings.Repeat("长", 60)
	info2 := summaryChat(t, root, "s2", "t", userMsg(long))
	got := Summarize(info2.Dir).Preview
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("long preview %q was not truncated with an ellipsis", got)
	}
	if strings.ContainsAny(got, "\n\t\r") {
		t.Fatalf("preview %q carries a line break or tab", got)
	}
	if cols := displayCols(got); cols > PreviewCols {
		t.Fatalf("preview columns = %d, want at most %d", cols, PreviewCols)
	}
}

func displayCols(s string) int {
	n := 0
	for _, r := range s {
		n += runeCols(r)
	}
	return n
}

// TestRowLineColumns checks the tab-separated protocol line: six columns
// always, with the title and preview cleaned so tabs never split a row.
func TestRowLineColumns(t *testing.T) {
	root := t.TempDir()
	info := summaryChat(t, root, "s1", "标题\t带制表符", userMsg("a\tb\nc"))
	row := RowOf(info)
	line := row.Line()
	parts := strings.Split(line, "\t")
	if len(parts) != 6 {
		t.Fatalf("Line() has %d columns, want 6: %q", len(parts), line)
	}
	if parts[0] != "s1" || parts[1] != "标题 带制表符" || parts[2] != "2026-12-29 20:01" || parts[3] != "1 turns" || parts[4] != "a b c" || parts[5] != "0" {
		t.Fatalf("Line() = %q", line)
	}
}

// TestSummarizeCacheFollowsTranscript checks the summary cache refreshes
// when the transcript changes, so a chat that just failed shows the badge.
func TestSummarizeCacheFollowsTranscript(t *testing.T) {
	root := t.TempDir()
	info := summaryChat(t, root, "s1", "t", userMsg("hello"))
	if got := Summarize(info.Dir); got.Preview != "hello" || got.FailedTurns != 0 {
		t.Fatalf("first summary = %+v", got)
	}
	path := filepath.Join(info.Dir, "transcript.json")
	body := `{"items":[` + userMsg("hello") + `,` + userMsg(transcript.FailedTurnMarker+" kept.") + `]}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)
	if got := Summarize(info.Dir); got.FailedTurns != 1 {
		t.Fatalf("summary after transcript change = %+v, want 1 failed turn", got)
	}
}
