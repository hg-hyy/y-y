package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestChat sends a question and waits for the demo's answer.
func TestChat(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("Why did signups drop last week?")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Why did signups drop last week?") {
		t.Fatalf("no question in %q", tt.Texts())
	}

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("What changed last week") && len(a.turns.Peek()) == 2 && a.turns.Peek()[1].done.Peek() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	reply := a.turns.Peek()[1]
	if !reply.done.Peek() {
		t.Fatalf("the reply never finished; text %q", reply.text.Peek())
	}
	if !strings.Contains(reply.text.Peek(), "Signups fell") {
		t.Fatalf("unexpected reply %q", reply.text.Peek())
	}
	if n := len(reply.steps.Peek()); n != 3 {
		t.Fatalf("%d steps, want 3", n)
	}
	if a.list == nil || !a.list.Valid() || !a.list.AtEnd() {
		t.Fatal("the thread did not follow the answer to its end")
	}
}

// TestSnapshots draws the window offscreen, for the screenshots of the README.
func TestSnapshots(t *testing.T) {
	if os.Getenv("YY_SNAPSHOT") == "" {
		t.Skip("set YY_SNAPSHOT=1 to write the screenshots")
	}
	dir := "screenshots"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, a *app) {
		img := ui.Render(a.view, 1120, 760, 2)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for _, mode := range []string{"dark", "light"} {
		empty := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: mode})
		save("yy-"+mode+"-empty.png", empty)

		done := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: mode})
		seedConversation(done, false)
		save("yy-"+mode+"-answer.png", done)
	}

	running := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(running, true)
	// A run in flight is a scrolled state: only a Tester gets there, in the
	// frames a window would draw, so its framebuffer is the picture.
	tt := ui.NewTester(running.view, 1120, 760)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if running.list == nil || !running.list.AtEnd() {
		t.Fatal("the running thread did not follow its end")
	}
	writePNG(t, filepath.Join(dir, "yy-dark-running.png"), tt.Image())
	tt.Close()

	// The panel, on a folder of its own, as the README shows it.
	panel := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(panel, false)
	root := `C:\Users\you\Documents\yy`
	panel.projects.Set([]*project{
		{id: 1, name: ui.NewSignal("yy"), path: root},
		{id: 2, name: ui.NewSignal("ai-path"), path: `C:\Users\you\Documents\ai-path`},
	})
	panel.projID.Set(1)
	panel.dirPath.Set(root)
	panel.entries.Set([]fsEntry{
		{path: root + `\design`, name: "design", dir: true},
		{path: root + `\notes.md`, name: "notes.md", size: 2048},
		{path: root + `\plan.md`, name: "plan.md", size: 1536},
		{path: root + `\budget.csv`, name: "budget.csv", size: 9420},
		{path: root + `\screenshot.png`, name: "screenshot.png", size: 384000},
	})
	panel.panel.Set(true)
	panel.panelTab.Set(tabFiles)
	pt := ui.NewTester(panel.view, 1200, 760)
	pt.Frame()
	pt.Advance(400 * time.Millisecond)
	pt.Frame()
	writePNG(t, filepath.Join(dir, "yy-dark-panel.png"), pt.Image())
	pt.Close()
}

// seedConversation fills a window with the demo's first exchange, finished or
// part way through.
func seedConversation(a *app, running bool) {
	now := time.Now()
	began := now.Add(-16 * time.Second)
	a.ids = 2
	question := "Why did signups drop last week? Check the funnel and the release notes."
	user := &turn{
		id:    1,
		conv:  a.cur.id,
		mine:  true,
		text:  ui.NewSignal(question),
		done:  ui.NewSignal(true),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: began,
	}
	reply := &turn{
		id:    2,
		conv:  a.cur.id,
		mine:  false,
		text:  ui.NewSignal(""),
		done:  ui.NewSignal(false),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: began.Add(time.Second),
	}
	mk := func(id int, lead, strong, tail string, start time.Time, took time.Duration, finished bool) *step {
		st := &step{
			id:      id,
			lead:    lead,
			strong:  strong,
			tail:    tail,
			started: start,
			done:    ui.NewSignal(false),
		}
		if finished {
			st.doneAt = start.Add(took)
			st.done.Set(true)
		}
		return st
	}
	steps := []*step{
		mk(10, "Read ", "3 dashboards", " and 12 release notes", began.Add(time.Second), 4*time.Second, true),
		mk(11, "Compared ", "8,412 sessions", " across two weeks", began.Add(5*time.Second), 7*time.Second, true),
		mk(12, "Writing ", "a short summary", "", began.Add(12*time.Second), 3*time.Second, !running),
	}
	reply.steps.Set(steps)
	text := demoReplies[0].text
	if running {
		// Cut at a paragraph, as a reply half written would end.
		cut := len(text) * 11 / 12
		if i := strings.LastIndex(text[:cut], "\n\n"); i > 0 {
			cut = i
		}
		text = text[:cut]
		a.md = &markdown.Options{
			Theme:  markdownOptions().Theme,
			Reveal: &markdown.Reveal{Unit: markdown.AtOnce},
		}
	} else {
		reply.done.Set(true)
	}
	reply.text.Set(text)
	a.turns.Set([]*turn{user, reply})
	a.busy.Set(running)
	a.now.Set(now)
}
