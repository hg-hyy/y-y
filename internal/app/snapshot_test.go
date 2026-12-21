package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// TestSnapshots draws the window offscreen, for the screenshots of the README.
func TestSnapshots(t *testing.T) {
	isolateProfile(t)
	if os.Getenv("YY_SNAPSHOT") == "" {
		t.Skip("set YY_SNAPSHOT=1 to write the screenshots")
	}
	dir := filepath.Join("..", "..", "screenshots")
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
		empty := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: mode})
		save("yy-"+mode+"-empty.png", empty)

		done := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: mode})
		seedConversation(done, false)
		save("yy-"+mode+"-answer.png", done)
	}

	running := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(running, true)
	// A run in flight is a scrolled state: only a Tester gets there, in the
	// frames a window would draw, so its framebuffer is the picture.
	tt := ui.NewTester(running.view, 1120, 760)
	tt.Frame()
	// The answer lays out over a few frames; a run streaming it pins the
	// thread to its end as it grows, so the picture pins it the same way.
	tt.Advance(300 * time.Millisecond)
	running.pinToEnd()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if running.list == nil || !running.list.AtEnd() {
		t.Fatal("the running thread did not follow its end")
	}
	writePNG(t, filepath.Join(dir, "yy-dark-running.png"), tt.Image())
	tt.Close()

	// The panel, on a folder of its own, as the README shows it.
	panel := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(panel, false)
	root := `C:\Users\you\Documents\yy`
	panel.projects.Set([]*project{
		{id: 1, name: ui.NewSignal("yy"), path: root, open: ui.NewSignal(true)},
		{id: 2, name: ui.NewSignal("ai-path"), path: `C:\Users\you\Documents\ai-path`, open: ui.NewSignal(true)},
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

	// The context usage panel over a chat that has a service count.
	ctx := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark"})
	seedConversation(ctx, false)
	if st, err := transcript.Open(t.TempDir()); err == nil {
		st.ReplaceItems([]*message.Message{
			message.NewText("<context>\n<skills>\n- alpha\n</skills>\n<mcp>\n- github\n</mcp>\n</context>\n\nhello"),
			message.NewText("first answer"),
		})
		st.SetMeta(func(m *transcript.Meta) { m.LastContextTokens = 51000 })
		ctx.cur.store = st
	}
	ct := ui.NewTester(ctx.view, 1120, 760)
	ct.Frame()
	if err := ct.Click("Context usage"); err == nil {
		ct.Frame()
		ct.Advance(300 * time.Millisecond)
		ct.Frame()
		writePNG(t, filepath.Join(dir, "yy-dark-context.png"), ct.Image())
	}
	ct.Close()
}

// seedConversation fills a window with a finished exchange, or one part way
// through, so the thread can be rendered offscreen.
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
	text := sampleReport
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
		reply.finishedAt = now
	}
	reply.text.Set(text)
	a.turns.Set([]*turn{user, reply})
	a.busy.Set(running)
	a.now.Set(now)
}
