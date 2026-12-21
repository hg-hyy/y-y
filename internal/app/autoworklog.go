package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/memory"
)

// The automatic work log: a finished turn that changed files or made several
// tool calls is written to the task work log once its chat has sat idle for a
// while, unless the model already wrote an entry for it with worklog_write.
// It is deterministic and costs no model call: the entry is assembled from
// what the turn already showed (the prompt, the final reply, the tools it
// called, the files it wrote, how long it took), so the log still records the
// task when the model forgets the standing rule. An entry the model writes
// itself is richer (dead ends, open questions); this one is the floor.
//
// The same gating as the work-log tools applies: memory on, folder trusted,
// tools writable (not plan, grill, tools-minimal or unsafe). Plain questions
// are never logged, and a turn whose model already called worklog_write is
// left alone, so nothing is recorded twice.

// autoWorklogIdle is how long a chat must sit with no new message before a
// finished turn's entry is written. A variable so tests can shorten it.
var autoWorklogIdle = 45 * time.Second

// autoWorklogCand is one finished turn waiting for the idle writer: what was
// asked, how it ended and what it touched. It is collected while the run is
// in flight and frozen by autoWorklog.finish.
type autoWorklogCand struct {
	conv    int
	root    string
	trusted bool
	prompt  string
	reply   string
	calls   []string
	files   []string
	began   time.Time
	ended   time.Time
	err     error
	// timer is the idle timer armed on the window thread; nil once fired.
	timer *time.Timer
}

// autoWorklog collects one run's facts on the run's goroutine.
type autoWorklog struct {
	mu   sync.Mutex
	cand autoWorklogCand
}

func newAutoWorklog(t *turn, prompt string, trusted bool, root string) *autoWorklog {
	return &autoWorklog{cand: autoWorklogCand{
		conv:    t.conv,
		root:    root,
		trusted: trusted,
		prompt:  prompt,
		began:   t.began,
	}}
}

func (w *autoWorklog) addCall(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	w.mu.Lock()
	w.cand.calls = append(w.cand.calls, name)
	w.mu.Unlock()
}

func (w *autoWorklog) addFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, f := range w.cand.files {
		if f == path {
			return
		}
	}
	if len(w.cand.files) < 16 {
		w.cand.files = append(w.cand.files, path)
	}
}

func (w *autoWorklog) setText(text string) {
	w.mu.Lock()
	w.cand.reply = text
	w.mu.Unlock()
}

// finish freezes the candidate with how the run ended.
func (w *autoWorklog) finish(err error) *autoWorklogCand {
	w.mu.Lock()
	defer w.mu.Unlock()
	c := w.cand
	c.calls = append([]string(nil), w.cand.calls...)
	c.files = append([]string(nil), w.cand.files...)
	c.ended = time.Now()
	c.err = err
	return &c
}

// autoWorklogOn reports whether a finished turn may be written to the work
// log: memory is on, the folder is trusted, the work-log tools would be
// writable in this mode, the turn succeeded, the model did not write the
// entry itself, and the turn did real work (changed a file or called at least
// two tools). Called on the window thread.
func (a *app) autoWorklogOn(c *autoWorklogCand) bool {
	if c == nil || c.err != nil || !c.trusted {
		return false
	}
	if !a.cfgCopy().memoryOn() || a.toolsMinimal() || a.readOnlyOn() {
		return false
	}
	if a.approval != nil && a.mode() == approval.Unsafe {
		return false
	}
	if !a.toolsOn("memory_read") {
		return false
	}
	for _, name := range c.calls {
		if name == "worklog_write" {
			return false
		}
	}
	if len(c.files) == 0 && len(c.calls) < 2 {
		return false
	}
	return autoWorklogTask(c.prompt) != ""
}

// scheduleAutoWorklog arms the idle writer for a finished turn. A turn that
// does not qualify is left alone; a chat that already has one pending gets
// its timer replaced (the newer turn is the one worth recording).
func (a *app) scheduleAutoWorklog(t *turn) {
	if t == nil || t.mine || t.auto == nil || !a.autoWorklogOn(t.auto) {
		return
	}
	cand := t.auto
	a.autoMu.Lock()
	defer a.autoMu.Unlock()
	if a.autoClosed {
		return
	}
	if a.autoPending == nil {
		a.autoPending = map[int]*autoWorklogCand{}
	}
	if old := a.autoPending[cand.conv]; old != nil && old.timer != nil {
		old.timer.Stop()
	}
	cand.timer = time.AfterFunc(autoWorklogIdle, func() {
		a.post(func() { a.fireAutoWorklog(cand) })
	})
	a.autoPending[cand.conv] = cand
}

// fireAutoWorklog writes a pending turn once its idle timer fires, on the
// window thread, unless it was flushed, replaced or the app is closing.
func (a *app) fireAutoWorklog(cand *autoWorklogCand) {
	a.autoMu.Lock()
	if a.autoClosed || a.autoPending[cand.conv] != cand {
		a.autoMu.Unlock()
		return
	}
	delete(a.autoPending, cand.conv)
	a.autoMu.Unlock()
	a.writeAutoWorklog(cand)
}

// flushAutoWorklog writes a chat's pending turn now, before a new message
// starts: the idle window is over, and the earlier task should not be lost
// just because the person came back quickly. Called on the window thread.
func (a *app) flushAutoWorklog(conv int) {
	a.autoMu.Lock()
	cand := a.autoPending[conv]
	if cand != nil {
		delete(a.autoPending, conv)
		if cand.timer != nil {
			cand.timer.Stop()
		}
	}
	a.autoMu.Unlock()
	if cand != nil {
		a.writeAutoWorklog(cand)
	}
}

// stopAutoWorklogs stops every pending idle timer. With flush true (quitting
// yy) the pending turns are written first so a task finished just before
// closing is not lost; tests and headless teardown drop them.
func (a *app) stopAutoWorklogs(flush bool) {
	a.autoMu.Lock()
	a.autoClosed = true
	pending := make([]*autoWorklogCand, 0, len(a.autoPending))
	for id, cand := range a.autoPending {
		if cand.timer != nil {
			cand.timer.Stop()
		}
		delete(a.autoPending, id)
		pending = append(pending, cand)
	}
	a.autoMu.Unlock()
	if !flush {
		return
	}
	for _, cand := range pending {
		a.writeAutoWorklog(cand)
	}
}

// writeAutoWorklog appends the turn's entry to the task work log. It re-checks
// the gates because the settings or the mode may have changed while the chat
// sat idle, and drops the turn if its chat was deleted meanwhile.
func (a *app) writeAutoWorklog(cand *autoWorklogCand) {
	if !a.autoWorklogOn(cand) {
		return
	}
	if c := a.conversationByID(cand.conv); c == nil || c.deleted {
		return
	}
	root, err := memoryRoot()
	if err != nil {
		return
	}
	if _, err := memory.New(root).AppendWorklog(time.Now(), autoWorklogEntry(cand)); err != nil {
		applog.Printf("automatic work-log entry was not written: %v", err)
	}
}

// autoWorklogTask is the person's question without the <context> block, on
// one line: the entry's task title.
func autoWorklogTask(prompt string) string {
	p := strings.TrimSpace(prompt)
	if strings.HasPrefix(p, "<context>") {
		if i := strings.Index(p, "</context>"); i >= 0 {
			p = strings.TrimSpace(p[i+len("</context>"):])
		}
	}
	for _, line := range strings.Split(p, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// autoWorklogReply is the first line of the final reply: what came out.
func autoWorklogReply(reply string) string {
	for _, line := range strings.Split(reply, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// clipBytes cuts s to at most max bytes on a rune boundary, with an ellipsis
// inside the budget, so an entry never trips WorklogEntryBytes.
func clipBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	const ellipsis = "…"
	budget := max - len(ellipsis)
	if budget <= 0 {
		return ""
	}
	n := 0
	for i := range s {
		if i > budget {
			break
		}
		n = i
	}
	if n == 0 {
		return ""
	}
	return s[:n] + ellipsis
}

// relFiles names the files the turn wrote or edited relative to the chat's
// folder when they live under it, deduplicated and bounded.
func (c *autoWorklogCand) relFiles() []string {
	out := make([]string, 0, len(c.files))
	for _, f := range c.files {
		name := f
		if filepath.IsAbs(name) && c.root != "" {
			if rel, err := filepath.Rel(c.root, name); err == nil && !strings.HasPrefix(rel, "..") {
				name = rel
			}
		}
		name = filepath.ToSlash(clipBytes(name, 60))
		dup := false
		for _, seen := range out {
			if seen == name {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, name)
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// autoWorklogEntry builds the six-field entry from what the turn showed:
// task is the person's line, result the first line of the final reply (or
// the tool-call count when the reply is empty), decisions the files changed,
// environment the chat's folder, and cost the calls and the wall time.
func autoWorklogEntry(c *autoWorklogCand) memory.WorklogEntry {
	task := clipBytes(oneLineText(autoWorklogTask(c.prompt), 80), 140)
	result := clipBytes(oneLineText(autoWorklogReply(c.reply), 140), 260)
	if result == "" {
		result = fmt.Sprintf("Completed with %d tool calls.", len(c.calls))
	}
	decisions := ""
	if files := c.relFiles(); len(files) > 0 {
		decisions = clipBytes("edited "+strings.Join(files, ", "), 200)
	}
	environment := ""
	if c.root != "" {
		environment = clipBytes("cwd: "+c.root, 140)
	}
	cost := fmt.Sprintf("%d tool calls, %s", len(c.calls), formatSpan(c.ended.Sub(c.began)))
	return memory.WorklogEntry{
		Task:        task,
		Result:      result,
		Decisions:   decisions,
		Environment: environment,
		Cost:        cost,
	}
}
