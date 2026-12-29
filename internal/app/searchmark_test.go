package app

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestHighlightMarkdownTerms checks the Markdown marking an opened search
// result puts on its words: plain text and emphasis get <mark>, while code,
// links, URLs, existing tags and syntax-carrying terms are left as written.
func TestHighlightMarkdownTerms(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		terms []string
		want  string
	}{
		{
			name:  "plain text",
			in:    "the zebra escaped",
			terms: []string{"zebra"},
			want:  "the <mark>zebra</mark> escaped",
		},
		{
			name:  "case and every occurrence",
			in:    "Zebra and ZEBRA",
			terms: []string{"zebra"},
			want:  "<mark>Zebra</mark> and <mark>ZEBRA</mark>",
		},
		{
			name:  "emphasis around the word",
			in:    "the **zebra** plan",
			terms: []string{"zebra"},
			want:  "the **<mark>zebra</mark>** plan",
		},
		{
			name:  "inline code marked as code html",
			in:    "run `zebra` then zebra",
			terms: []string{"zebra"},
			want:  "run <code><mark>zebra</mark></code> then <mark>zebra</mark>",
		},
		{
			name:  "path inside inline code",
			in:    "see `docs/handover.md` and `docs/other.md`",
			terms: []string{"handover"},
			want:  "see <code>docs/<mark>handover</mark>.md</code> and `docs/other.md`",
		},
		{
			name:  "unsafe code span stays backticks",
			in:    "run `zebra*` then zebra",
			terms: []string{"zebra"},
			want:  "run `zebra*` then <mark>zebra</mark>",
		},
		{
			name:  "inline code in link stays backticks",
			in:    "[`zebra`](https://example.test) and zebra",
			terms: []string{"zebra"},
			want:  "[`zebra`](https://example.test) and <mark>zebra</mark>",
		},
		{
			name:  "code fence untouched",
			in:    "```\nzebra\n```\nzebra",
			terms: []string{"zebra"},
			want:  "```\nzebra\n```\n<mark>zebra</mark>",
		},
		{
			name:  "indented code untouched",
			in:    "    zebra\nzebra",
			terms: []string{"zebra"},
			want:  "    zebra\n<mark>zebra</mark>",
		},
		{
			name:  "link untouched",
			in:    "[zebra](https://zebra.example) and zebra",
			terms: []string{"zebra"},
			want:  "[zebra](https://zebra.example) and <mark>zebra</mark>",
		},
		{
			name:  "bare url untouched",
			in:    "https://zebra.example and zebra",
			terms: []string{"zebra"},
			want:  "https://zebra.example and <mark>zebra</mark>",
		},
		{
			name:  "tag untouched",
			in:    "a <span>zebra</span> tag",
			terms: []string{"zebra"},
			want:  "a <span><mark>zebra</mark></span> tag",
		},
		{
			name:  "syntax term skipped",
			in:    "a * b * c",
			terms: []string{"*"},
			want:  "a * b * c",
		},
		{
			name:  "overlapping terms merged",
			in:    "xfzebra",
			terms: []string{"zebra", "fzeb"},
			want:  "x<mark>fzebra</mark>",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := highlightMarkdownTerms(tc.in, tc.terms); got != tc.want {
				t.Fatalf("highlightMarkdownTerms(%q, %v) = %q, want %q", tc.in, tc.terms, got, tc.want)
			}
		})
	}
}

// TestHighlightedTextParts checks a prompt's plain text is split into the
// normal runs and the runs carrying a search result's matched words.
func TestHighlightedTextParts(t *testing.T) {
	base := s.Of(s.FontSize(14.5), s.TextColor(fgText))
	parts := highlightedTextParts("first zebra question", []string{"zebra"}, base)
	if len(parts) != 3 {
		t.Fatalf("parts = %+v, want 3", parts)
	}
	if parts[0].text != "first " || parts[1].text != "zebra" || parts[2].text != " question" {
		t.Fatalf("parts = %+v, want the match split out", parts)
	}
	if parts[1].attr == parts[0].attr {
		t.Fatal("the matched run has the same style as the text around it")
	}
	if parts[0].attr != parts[2].attr {
		t.Fatal("the text around the match changed style")
	}
	if one := highlightedTextParts("no match here", []string{"zebra"}, base); len(one) != 1 || one[0].attr != base {
		t.Fatalf("a text without the term = %+v, want one normal part", one)
	}
}

// sidebarWindowWith opens a window on the profile's existing sessions.
func sidebarWindowWith(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestSidebarSearchLocatesChatAndHighlightsMatch: picking a chat-text match
// opens its chat, lists that chat in the sidebar even though the title
// filter does not match it, and marks the matched words in the opened turn.
func TestSidebarSearchLocatesChatAndHighlightsMatch(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-alpha", "Alpha notes", false, now.Add(-time.Hour), 2,
		`{"role":"user","contents":[{"type":"text","text":"first question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"first answer"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"tell me about the animal"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"the zebra escaped from **garden**"}]}`)
	writeSearchSession(t, "s-beta", "Beta notes", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"plain question"}]},`+
			`{"role":"assistant","id":"3","contents":[{"type":"text","text":"plain answer"}]}`)
	a, tt := sidebarWindowWith(t)
	if a.cur == nil || a.cur.sid != "s-beta" {
		t.Fatalf("the newest chat is not on show at start: %v", a.cur)
	}
	a.chatsOpen.Set(false)
	tt.Frame()

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows != 1 {
		t.Fatalf("zebra lists %d chat-text matches, want 1: %q", rows, tt.Texts())
	}
	if got := openChatRows(tt); got != 0 {
		t.Fatalf("the title filter shows %d chats before the click, want 0: %q", got, tt.Texts())
	}
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-alpha" {
		t.Fatalf("clicking the match opened %v, want Alpha notes", a.cur)
	}
	if loc := a.sideSearchUI().located.Peek(); loc != a.cur.id {
		t.Fatalf("located chat = %d, want the opened chat %d", loc, a.cur.id)
	}
	if !a.chatsOpen.Peek() {
		t.Fatal("locating the chat did not unfold CHATS")
	}
	if got := openChatRows(tt); got != 1 {
		t.Fatalf("the sidebar shows %d chats while the filter is on, want the located chat: %q", got, tt.Texts())
	}
	var row ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleListItem && ai.Name == "Alpha notes" {
			row = ai.Bounds
		}
	}
	if row.H == 0 || row.Y < 0 || row.Y+row.H > 760 {
		t.Fatalf("the located chat row is outside the window: %+v", row)
	}

	var userTurn, replyTurn, firstReply *turn
	for _, tr := range a.turns.Peek() {
		switch {
		case tr.mine && strings.Contains(tr.text.Peek(), "animal"):
			userTurn = tr
		case tr.mine:
			if firstReply == nil {
				firstReply = tr
			}
		case strings.Contains(tr.text.Peek(), "zebra"):
			replyTurn = tr
		}
	}
	if userTurn == nil || replyTurn == nil {
		t.Fatalf("the opened chat lacks the matched turn: %+v", a.turns.Peek())
	}
	if terms := a.searchTermsFor(userTurn); len(terms) != 1 || terms[0] != "zebra" {
		t.Fatalf("the question's highlight terms = %v, want [zebra]", terms)
	}
	if terms := a.searchTermsFor(replyTurn); len(terms) != 1 || terms[0] != "zebra" {
		t.Fatalf("the reply's highlight terms = %v, want [zebra]", terms)
	}
	if firstReply != nil && len(a.searchTermsFor(firstReply)) != 0 {
		t.Fatalf("an earlier turn is highlighted: %v", a.searchTermsFor(firstReply))
	}
	got := a.replyDisplay(replyTurn)
	if !strings.Contains(got, "the <mark>zebra</mark> escaped from **garden**") {
		t.Fatalf("the reply display = %q, want the matched word marked in its Markdown", got)
	}
	// The mark reaches the window: clearing it takes the warm mark pixels
	// in the reply away.
	warm := func() int {
		im := tt.Image()
		n := 0
		for y := im.Rect.Min.Y; y < im.Rect.Max.Y; y++ {
			for x := im.Rect.Min.X; x < im.Rect.Max.X; x++ {
				o := im.PixOffset(x, y)
				r, g, b := int(im.Pix[o]), int(im.Pix[o+1]), int(im.Pix[o+2])
				if r > 70 && g > 55 && b < 90 && r > g && g > b {
					n++
				}
			}
		}
		return n
	}
	marked := warm()
	a.clearSearchMark()
	tt.Frame()
	tt.Frame()
	cleared := warm()
	if marked <= cleared+40 {
		t.Fatalf("the marked reply has %d warm pixels, cleared %d: the highlight is not drawn", marked, cleared)
	}

	// A new search drops the located chat again.
	a.cancelSidebarSearch()
	tt.Frame()
	if a.sideSearchUI().located.Peek() != 0 {
		t.Fatal("cancelling the search kept the located chat")
	}
	if got := openChatRows(tt); got != 0 {
		t.Fatalf("the filter shows %d chats after the search was dropped, want 0", got)
	}
}

// TestSearchHitLeavesChatBackgroundPlain checks that opening a chat-text
// match marks only the matched words: the turn's row keeps the chat's own
// background instead of a full-width highlight band.
func TestSearchHitLeavesChatBackgroundPlain(t *testing.T) {
	isolateProfile(t)
	writeSearchSession(t, "s-plain", "Plain chat", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"tell me about the animal"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the zebra escaped from the garden"}]}`)
	a, tt := sidebarWindowWith(t)
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	var reply *turn
	for _, tr := range a.turns.Peek() {
		if tr.mine && strings.Contains(tr.text.Peek(), "animal") {
			reply = nil
		}
		if !tr.mine && strings.Contains(tr.text.Peek(), "zebra") {
			reply = tr
		}
	}
	if reply == nil {
		t.Fatalf("the opened chat lacks the matched reply: %+v", a.turns.Peek())
	}
	if terms := a.searchTermsFor(reply); len(terms) == 0 {
		t.Fatal("the matched reply has no highlight terms")
	}
	if !strings.Contains(a.replyDisplay(reply), "<mark>zebra</mark>") {
		t.Fatalf("the matched word is not marked: %q", a.replyDisplay(reply))
	}
	// The dark theme's hover surface is #26262B: a row highlighted as a
	// whole paints a tall band of it in the chat pane's left gutter, which
	// no matched word reaches. A one-pixel divider can share the color, so
	// only a run taller than that counts as a band.
	im := tt.Image()
	tallest := 0
	for x := 320; x < 360 && x < im.Rect.Max.X; x++ {
		run := 0
		for y := im.Rect.Min.Y; y < im.Rect.Max.Y; y++ {
			o := im.PixOffset(x, y)
			if im.Pix[o] == 0x26 && im.Pix[o+1] == 0x26 && im.Pix[o+2] == 0x2B {
				run++
				if run > tallest {
					tallest = run
				}
			} else {
				run = 0
			}
		}
	}
	if tallest >= 4 {
		t.Fatalf("the chat pane shows a %d-pixel tall row background band, want only the matched words highlighted", tallest)
	}
}

// TestSearchResultScrollsSidebarChatIntoView: a matched chat far down the
// list, whose row the title filter already lists, is scrolled into view
// when its search result opens, so the sidebar shows where the chat is.
func TestSearchResultScrollsSidebarChatIntoView(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-target", "Needle target", false, now.Add(-3*time.Hour), 1,
		`{"role":"user","contents":[{"type":"text","text":"old question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the needle is here"}]}`)
	for i := 0; i < 30; i++ {
		// Their titles match the query too, so the list is already long and
		// the located chat stays at its end, out of view.
		writeSearchSession(t, fmt.Sprintf("s-recent-%02d", i), fmt.Sprintf("Needle chat %02d", i), false,
			now.Add(-time.Duration(i)*time.Minute), 1,
			fmt.Sprintf(`{"role":"user","contents":[{"type":"text","text":"question %d"}]},`+
				`{"role":"assistant","id":"%d","contents":[{"type":"text","text":"answer %d"}]}`, i, i+2, i))
	}
	a, tt := sidebarWindowWith(t)
	if a.cur == nil || a.cur.sid != "s-recent-00" {
		t.Fatalf("the newest chat is not on show at start: %v", a.cur)
	}

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("needle")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows != 1 {
		t.Fatalf("needle lists %d matches, want 1: %q", rows, tt.Texts())
	}
	if got := openChatRows(tt); got < 30 {
		t.Fatalf("the title filter shows %d chats before the click, want the long list", got)
	}
	rowOf := func() ui.Rect {
		var row ui.Rect
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleListItem && ai.Name == "Needle target" {
				row = ai.Bounds
			}
		}
		return row
	}
	if before := rowOf(); before.H > 0 && before.Y >= 0 && before.Y+before.H <= 760 {
		t.Fatalf("the located chat row is already in view before the click: %+v", before)
	}
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-target" {
		t.Fatalf("clicking the match opened %v, want Needle target", a.cur)
	}
	row := rowOf()
	if row.H == 0 || row.Y < 0 || row.Y+row.H > 760 || row.W == 0 {
		t.Fatalf("the located chat row is outside the window: %+v", row)
	}
}

// TestSearchHighlightMarksQuestion checks the matched words are marked in
// the reader's own message too, not only in a reply.
func TestSearchHighlightMarksQuestion(t *testing.T) {
	isolateProfile(t)
	writeSearchSession(t, "s-ask", "Ask chat", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"what about the zebra here"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"plain answer"}]}`)
	a, tt := sidebarWindowWith(t)
	warm := func() int {
		im := tt.Image()
		n := 0
		for y := im.Rect.Min.Y; y < im.Rect.Max.Y; y++ {
			for x := im.Rect.Min.X; x < im.Rect.Max.X; x++ {
				o := im.PixOffset(x, y)
				r, g, b := int(im.Pix[o]), int(im.Pix[o+1]), int(im.Pix[o+2])
				if r > 70 && g > 55 && b < 90 && r > g && g > b {
					n++
				}
			}
		}
		return n
	}
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	marked := warm()
	a.clearSearchMark()
	tt.Frame()
	tt.Frame()
	cleared := warm()
	if marked <= cleared+40 {
		t.Fatalf("the marked question has %d warm pixels, cleared %d: the prompt match is not drawn", marked, cleared)
	}
	for _, tr := range a.turns.Peek() {
		if !tr.mine && strings.Contains(a.replyDisplay(tr), "<mark>") {
			t.Fatalf("the reply without the term was marked: %q", a.replyDisplay(tr))
		}
	}
}

// TestSearchHitLandsOnMatchDeepInLongReply: opening a search result whose
// match sits deep in a long reply switches to that chat and scrolls the
// matched block into view instead of stopping at the top of the reply, and
// a match inside inline code is marked there.
func TestSearchHitLandsOnMatchDeepInLongReply(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	filler := strings.Repeat("Filler paragraph that pushes the match far down the reply.\n\n", 40)
	reply := filler + "More details are in `docs/handover.md` for the reader.\n\n" + "MATCHMARKERPARAGRAPH"
	items := `{"role":"user","contents":[{"type":"text","text":"please summarize the repo"}]},` +
		`{"role":"assistant","id":"1","contents":[{"type":"text","text":` + strconv.Quote(reply) + `}]}`
	writeSearchSession(t, "s-long", "Long reply", false, now.Add(-time.Hour), 1, items)
	writeSearchSession(t, "s-other", "Other chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"plain question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"plain answer"}]}`)
	a, tt := sidebarWindowWith(t)
	if a.cur == nil || a.cur.sid != "s-other" {
		t.Fatalf("the newest chat is not on show at start: %v", a.cur)
	}
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("handover")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows != 1 {
		t.Fatalf("handover lists %d chat-text matches, want 1: %q", rows, tt.Texts())
	}
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-long" {
		t.Fatalf("clicking the match opened %v, want Long reply", a.cur)
	}
	var replyTurn *turn
	for _, tr := range a.turns.Peek() {
		if !tr.mine {
			replyTurn = tr
		}
	}
	if replyTurn == nil {
		t.Fatal("the opened chat has no reply turn")
	}
	if got := a.replyDisplay(replyTurn); !strings.Contains(got, "<code>docs/<mark>handover</mark>.md</code>") {
		t.Fatalf("the inline code match is not marked: %q", got)
	}
	r, ok := tt.Find("MATCHMARKERPARAGRAPH")
	if !ok {
		t.Fatalf("the matched paragraph is not laid out in the window: %q", tt.Texts())
	}
	if r.Y < 0 || r.Y+r.H > 760 {
		t.Fatalf("the matched paragraph is off screen after opening the hit: %+v", r)
	}
}
