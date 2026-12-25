package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/platform"
	"yy/internal/workspacelock"
)

// headlessUsage is what an argument mistake prints to stderr.
const headlessUsage = platform.HeadlessUsage

// errNotHeadless says no headless flag was present.
var errNotHeadless = platform.ErrNotHeadless

// headlessOpts is what the command line asked for.
type headlessOpts = platform.HeadlessOpts

// headlessArgs reports whether the arguments ask for the headless entry.
func headlessArgs(args []string) bool { return platform.HeadlessArgs(args) }

// parseHeadless reads the headless flags.
func parseHeadless(args []string) (headlessOpts, error) { return platform.ParseHeadless(args) }

// runHeadless is the command line entry. It returns the process exit code, or
// -1 when the arguments are for the window.
func runHeadless(args []string, stdin io.Reader, stdout, stderr io.Writer, cfg config) int {
	approval.SetPIIGuard(cfg.piiGuard())
	o, err := parseHeadless(args)
	if errors.Is(err, errNotHeadless) {
		return -1
	}
	if err != nil {
		fmt.Fprintln(stderr, "yy: "+err.Error())
		fmt.Fprint(stderr, headlessUsage)
		return 2
	}
	if err := auditSelfCheck(); err != nil {
		prefix := "yy: warning: audit log failed its integrity check: "
		if errors.Is(err, audit.ErrUnavailable) {
			prefix = "yy: warning: audit log could not be reached: "
		}
		fmt.Fprintln(stderr, prefix+err.Error())
	}
	prompt := o.Prompt
	if prompt == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, "yy: could not read the prompt from stdin: "+err.Error())
			return 2
		}
		prompt = strings.TrimRight(string(data), "\r\n")
	}
	if strings.TrimSpace(prompt) == "" {
		fmt.Fprintln(stderr, "yy: the prompt is empty")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := newApp(cfg)
	defer a.releaseSessionLocks()
	defer a.model.closeResources()
	return a.runHeadless(ctx, o, prompt, stdout, stderr)
}

// headlessConversation is the chat the headless run works in: the most
// recently active chat with a transcript when -c is given, and a fresh chat
// outside any project otherwise.
func (a *app) headlessConversation(cont bool) *conversation {
	if cont {
		for _, c := range a.convs.Peek() {
			if !c.side && a.hasTranscript(c) {
				a.cur = c
				a.active.Set(c.id)
				a.projID.Set(c.proj)
				return c
			}
		}
	}
	a.convSeq++
	c := &conversation{
		id:       a.convSeq,
		sid:      newSessionID(a.convSeq),
		title:    ui.NewSignal("New chat"),
		began:    time.Now(),
		running:  ui.NewSignal(false),
		finished: ui.NewSignal(false),
	}
	a.convs.Update(func(cs []*conversation) []*conversation { return append([]*conversation{c}, cs...) })
	a.cur = c
	a.active.Set(c.id)
	a.projID.Set(0)
	a.turns.Set(nil)
	return c
}

// runHeadless runs one prompt through the same core the window uses, writing
// the answer to stdout (or NDJSON events when --json was given).
func (a *app) runHeadless(ctx context.Context, o headlessOpts, prompt string, stdout, stderr io.Writer) int {
	emit := platform.NewHeadlessEmitter(o.JSON, stdout, stderr)
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return emit.Fail("No API key set. Add one to the yy config first.")
	}
	c := a.headlessConversation(o.Cont)
	if c == nil {
		return emit.Fail("Could not open a chat.")
	}
	store := a.ensureStore(c)
	if store == nil {
		return emit.Fail(storeErrorText(c, "Could not open the chat's transcript folder."))
	}
	nameConversation(c, prompt)
	text := a.firstPrompt(c, store, prompt)
	f := a.folderFor(c)
	rc := &runContext{
		sessionID: c.sid,
		root:      f.cwd,
		cwd:       f.cwd,
		project:   f.project,
		trusted:   f.trusted,
		turn:      store.MetaCopy().Turn + 1,
	}
	// Steps are emitted from the update sink below; onStep stays nil so the
	// guard's invocation callback does not emit the same call twice.
	ctx = context.WithValue(ctx, runKey{}, rc)
	var full strings.Builder
	sink := runSink{
		text: func(s string) {
			prev := full.String()
			delta := s
			if strings.HasPrefix(s, prev) {
				delta = s[len(prev):]
			}
			full.Reset()
			full.WriteString(s)
			emit.Text(delta)
		},
		resetText: func() {
			full.Reset()
			emit.ResetText()
		},
		step:    func(callID, lead, strong, tail string) { emit.Step(callID, lead, strong, tail) },
		endStep: func(callID string) { emit.EndStep(callID) },
	}
	// Headless runs cannot ask: a call that needs approval is refused, and
	// the model sees why.
	ask := func(_ context.Context, call approval.Call) approval.Reply {
		emit.Approval(call)
		return approval.Reply{Answer: approval.AnswerDeny}
	}
	began := time.Now()
	// One chat at a time writes a folder: a headless run in the same project
	// as a running window chat is refused instead of overwriting its files.
	wsLock, err := workspacelock.Acquire(rc.root)
	if err != nil {
		return emit.Fail(workspaceLockError(rc.root, err).Error())
	}
	defer func() { _ = wsLock.Release() }()
	applog.Printf("headless run (model %s, prompt %d chars)", a.cfg.Model, len(prompt))
	if err := a.runCore(ctx, store, c.id, text, nil, began, sink, ask); err != nil {
		return emit.Fail(err.Error())
	}
	emit.Result(full.String(), store.MetaCopy(), time.Since(began))
	return 0
}
