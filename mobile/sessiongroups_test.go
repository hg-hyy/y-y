package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/remoteclient"
)

// TestGroupSessionsByDay checks the chat list groups chats by the day they
// were last updated: newest day first, the desktop's order kept inside a
// day, and chats without a readable date last under 更早.
func TestGroupSessionsByDay(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	ss := []remoteclient.Session{
		{ID: "s3", Title: "Older", Updated: "2026-12-20 10:00", Turns: "1 turns"},
		{ID: "s1", Title: "Today morning", Updated: "2026-12-28 09:00", Turns: "1 turns"},
		{ID: "s5", Title: "No date", Updated: "", Turns: "1 turns"},
		{ID: "s6", Title: "Today early", Updated: "2026-12-28 08:00", Turns: "2 turns"},
		{ID: "s2", Title: "Yesterday late", Updated: "2026-12-27 23:30", Turns: "1 turns"},
		{ID: "s4", Title: "Last year", Updated: "2025-12-31 23:00", Turns: "1 turns"},
		{ID: "s7", Title: "Bad date", Updated: "not a date", Turns: "1 turns"},
	}
	groups := groupSessions(ss, now)
	want := []struct {
		label string
		ids   string
	}{
		{"今天", "s1,s6"},
		{"昨天", "s2"},
		{"12月20日", "s3"},
		{"2025年12月31日", "s4"},
		{"更早", "s5,s7"},
	}
	if len(groups) != len(want) {
		t.Fatalf("groups = %d, want %d: %+v", len(groups), len(want), groups)
	}
	for i, w := range want {
		g := groups[i]
		if g.Label != w.label {
			t.Errorf("group %d label = %q, want %q", i, g.Label, w.label)
		}
		var ids []string
		for _, it := range g.Items {
			ids = append(ids, it.ID)
		}
		if got := strings.Join(ids, ","); got != w.ids {
			t.Errorf("group %d (%s) chats = %s, want %s", i, g.Label, got, w.ids)
		}
	}
}

// TestSessionListGroupsByDayAndFolds checks the chat list shows a heading
// per day, tapping a heading folds that day's chats (the heading and its
// count stay, the chats go), tapping again unfolds them, a quiet refresh
// keeps the fold, and typing a search opens folded days so a match is
// never hidden.
func TestSessionListGroupsByDayAndFolds(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	a.screen.Set("sessions")
	now := time.Now()
	today := now.Format("2006-01-02 15:04")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02 15:04")
	a.sessions.Set([]remoteclient.Session{
		{ID: "t1", Title: "Today chat", Updated: today, Turns: "1 turns"},
		{ID: "y1", Title: "Yesterday chat", Updated: yesterday, Turns: "1 turns"},
	})
	tt.Frame()
	for _, want := range []string{"今天", "昨天", "Today chat", "Yesterday chat"} {
		if !tt.HasText(want) {
			t.Fatalf("chat list lacks %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("切换 今天"); err != nil {
		t.Fatalf("click 今天 heading: %v", err)
	}
	tt.Frame()
	if tt.HasText("Today chat") {
		t.Fatalf("folded 今天 still shows its chat: %q", tt.Texts())
	}
	if !tt.HasText("昨天") || !tt.HasText("Yesterday chat") || !tt.HasText("今天") {
		t.Fatalf("folding 今天 hid other days or the heading: %q", tt.Texts())
	}

	// A quiet refresh replaces the list; the folded day stays folded.
	a.sessions.Set([]remoteclient.Session{
		{ID: "t1", Title: "Today chat", Updated: today, Turns: "2 turns"},
		{ID: "y1", Title: "Yesterday chat", Updated: yesterday, Turns: "1 turns"},
	})
	tt.Frame()
	if tt.HasText("Today chat") {
		t.Fatalf("a refresh unfolded 今天: %q", tt.Texts())
	}

	if err := tt.Click("切换 今天"); err != nil {
		t.Fatalf("click 今天 heading again: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Today chat") {
		t.Fatalf("unfolding 今天 did not show its chat: %q", tt.Texts())
	}

	// Fold 今天 again, then search: the search opens the folded day so the
	// matching chat is visible, and the filter still applies.
	if err := tt.Click("切换 今天"); err != nil {
		t.Fatalf("click 今天 heading third time: %v", err)
	}
	tt.Frame()
	if tt.HasText("Today chat") {
		t.Fatalf("今天 did not fold again: %q", tt.Texts())
	}
	a.query.Set("Today")
	tt.Frame()
	// The matching title is rendered as highlighted segments, so the query
	// match shows up as its own text node while the rest of the title follows.
	if !tt.HasText("Today") || !tt.HasText(" chat") || !tt.HasText("匹配 1 个会话") {
		t.Fatalf("a search left the matching chat folded away: %q", tt.Texts())
	}
	if tt.HasText("Yesterday chat") {
		t.Fatalf("the search filter stopped applying: %q", tt.Texts())
	}
}
