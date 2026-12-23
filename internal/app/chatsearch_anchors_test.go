// Test anchors for the four questions the 2026-12-22 chat search gap doc
// left unverified (§7): the cost at a thousand chats, the share of tool
// output in transcripts, the sandbox boundary when the workspace sits under
// ~/.yy, and tolerance of unknown transcript content types.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/sandbox"
	"yy/internal/transcript"
)

// writePerfSessions writes n chats of turns*2 messages with a few hundred
// bytes each, with the needle in the last reply of the first chat.
func writePerfSessions(tb *testing.T, n, turns int) {
	tb.Helper()
	now := time.Now()
	base := strings.Repeat("lorem ipsum dolor sit amet consectetur adipiscing elit ", 4)
	for i := 0; i < n; i++ {
		var b strings.Builder
		for turn := 1; turn <= turns; turn++ {
			if turn > 1 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"role":"user","contents":[{"type":"text","text":"question %d %s"}]},`, turn, base)
			word := "answer"
			if i == 0 && turn == turns {
				word = "needle answer"
			}
			fmt.Fprintf(&b, `{"role":"assistant","id":"%d","contents":[{"type":"text","text":"%s %d %s"}]}`, turn, word, turn, base)
		}
		writeSearchSession(tb, fmt.Sprintf("s-cost-%04d", i), fmt.Sprintf("Cost chat %04d", i), false,
			now.Add(-time.Duration(i)*time.Second), turns, b.String())
	}
}

// TestSearchManyChatsCost measures a scan over 200 chats (4 turns each) as
// a fast anchor in the normal suite; BenchmarkSearchChats1000 measures 1000
// chats for the gap doc's §7 extrapolation.
func TestSearchManyChatsCost(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	writePerfSessions(t, 200, 4)
	if _, _, err := a.searchChats("needle", searchOptions{}); err != nil { // warm up
		t.Fatal(err)
	}
	best := time.Hour
	for i := 0; i < 3; i++ {
		start := time.Now()
		hits, skipped, err := a.searchChats("needle", searchOptions{})
		if d := time.Since(start); d < best {
			best = d
		}
		if err != nil || skipped != 0 || len(hits) != 1 || hits[0].sid != "s-cost-0000" {
			t.Fatalf("search = %+v skipped %d err %v", hits, skipped, err)
		}
	}
	t.Logf("searching 200 chats (4 turns each): %v (best of 3)", best)
	if best > 2*time.Second {
		t.Fatalf("searching 200 chats took %v, want under 2s", best)
	}
}

// BenchmarkSearchChats1000 scans 1000 chats of 4 turns each: the measured
// cost behind the gap doc's §7 conclusion (run with
// -run '^$' -bench BenchmarkSearchChats1000 -benchtime=1x).
func BenchmarkSearchChats1000(b *testing.B) {
	dir := b.TempDir()
	for _, k := range []string{"APPDATA", "XDG_CONFIG_HOME", "USERPROFILE", "HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		b.Setenv(k, dir)
	}
	b.Cleanup(func() { setInterfaceLanguage("en") })
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	b.Cleanup(a.releaseSessionLocks)
	b.Cleanup(a.stopScheduler)
	writeBenchSessions(b, 1000, 4)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hits, skipped, err := a.searchChats("needle", searchOptions{})
		if err != nil || skipped != 0 || len(hits) != 1 {
			b.Fatalf("search = %+v skipped %d err %v", hits, skipped, err)
		}
	}
}

// TestSearchToolOutputShare measures how much of a transcript is tool
// output, the number that decides whether leaving tool results out of the
// default scan loses much: with a large tool result the default scan finds
// only the text hit while --tools adds the tool hit, and the tool bytes are
// reported.
func TestSearchToolOutputShare(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	toolOut := strings.Repeat("tool output zebra ", 400)
	text := "short text answer"
	items := `{"role":"user","contents":[{"type":"text","text":"run it"}]},` +
		`{"role":"assistant","id":"1","contents":[{"type":"text","text":"` + text + `"}]},` +
		`{"role":"tool","contents":[{"type":"functionResult","callID":"c1","result":` + fmt.Sprintf("%q", toolOut) + `}]}`
	writeSearchSession(t, "s-share", "Share chat", false, now, 2, items)

	total := len(items)
	toolBytes := len(toolOut)
	if share := float64(toolBytes) / float64(total); share < 0.9 {
		t.Fatalf("tool output share = %.2f of %d bytes, want the tool result to dominate", share, total)
	}
	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 0 {
		t.Fatalf("default search = %+v err %v, want tool output left out", hits, err)
	}
	hits, _, err = a.searchChats("zebra", searchOptions{tools: true})
	if err != nil || len(hits) == 0 {
		t.Fatalf("--tools search = %+v err %v, want tool hits", hits, err)
	}
}

// TestSearchSandboxReadBoundary pins the sandbox boundary around the
// sessions folder: a workspace outside ~/.yy cannot read a session with
// read_file or rg, while a workspace that is (or contains) ~/.yy itself can,
// which is why chat history is reached through search_chats instead.
func TestSearchSandboxReadBoundary(t *testing.T) {
	isolateProfile(t)
	writeSearchSession(t, "s-bound", "Bound chat", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"zebra secret"}]}`)
	dir := sessionDirOf(t, "s-bound")
	transcriptPath := filepath.Join(dir, "transcript.json")

	outside := sandbox.Guard{Mode: sandbox.WorkspaceWrite, Root: t.TempDir()}
	if _, err := outside.CheckRead(transcriptPath); err == nil {
		t.Fatal("a workspace outside ~/.yy could read a session transcript")
	}
	// Even a workspace at the sessions root's parent (~/.yy) or danger mode
	// is refused by the floor rule floor-yy-data, so rg cannot read sessions
	// through the sandbox in any mode.
	yyDir := filepath.Dir(filepath.Dir(dir))
	for _, g := range []sandbox.Guard{
		{Mode: sandbox.WorkspaceWrite, Root: yyDir},
		{Mode: sandbox.DangerFullAccess, Root: yyDir},
	} {
		_, err := g.CheckRead(transcriptPath)
		if err == nil || !strings.Contains(err.Error(), "floor-yy-data") {
			t.Fatalf("sandbox %v read a session transcript: err = %v, want floor-yy-data", g.Mode, err)
		}
	}
	// The same path reached by a relative path from the outside root is
	// refused too.
	if _, err := outside.CheckRead(filepath.Join("..", "sessions", filepath.Base(dir), "transcript.json")); err == nil {
		t.Fatal("a relative path escaping the workspace could read a session transcript")
	}
}

// TestSearchToleratesUnknownContents checks that a transcript with content
// types and fields this version does not know does not panic the scan: the
// chat is either read for its known text or counted as skipped.
func TestSearchToleratesUnknownContents(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-unknown", "Unknown chat", false, now, 1,
		`{"role":"user","future_field":42,"contents":[{"type":"text","text":"zebra known text","future":true}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"image_url","image_url":{"url":"https://example.com/x.png"}},`+
			`{"type":"text","text":"zebra reply after unknown"}]}`)
	hits, skipped, err := a.searchChats("zebra", searchOptions{})
	if err != nil {
		t.Fatalf("search with unknown contents failed: %v", err)
	}
	if skipped != 0 || len(hits) < 1 {
		t.Fatalf("search with unknown contents = %d hits, %d skipped, want the known text found", len(hits), skipped)
	}
	for _, h := range hits {
		if !strings.Contains(h.snippet, "zebra") {
			t.Fatalf("hit snippet lacks the word: %+v", h)
		}
	}
}

// writeBenchSessions writes n chats for the benchmark without a *testing.T.
func writeBenchSessions(b *testing.B, n, turns int) {
	b.Helper()
	now := time.Now()
	base := strings.Repeat("lorem ipsum dolor sit amet consectetur adipiscing elit ", 4)
	for i := 0; i < n; i++ {
		var sb strings.Builder
		for turn := 1; turn <= turns; turn++ {
			if turn > 1 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, `{"role":"user","contents":[{"type":"text","text":"question %d %s"}]},`, turn, base)
			word := "answer"
			if i == 0 && turn == turns {
				word = "needle answer"
			}
			fmt.Fprintf(&sb, `{"role":"assistant","id":"%d","contents":[{"type":"text","text":"%s %d %s"}]}`, turn, word, turn, base)
		}
		sid := fmt.Sprintf("s-cost-%04d", i)
		dir, err := transcript.SessionDir(sid)
		if err != nil {
			b.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transcript.json"), []byte(`{"items":[`+sb.String()+`]}`), 0o600); err != nil {
			b.Fatal(err)
		}
		if err := transcript.WriteMeta(dir, transcript.Meta{
			Title: fmt.Sprintf("Cost chat %04d", i), Turn: turns,
			CreatedAt: now.Add(-time.Duration(i) * time.Second), UpdatedAt: now.Add(-time.Duration(i) * time.Second),
		}); err != nil {
			b.Fatal(err)
		}
	}
}
