package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/transcript"
)

// headlessUsage is what an argument mistake prints to stderr.
const headlessUsage = `Usage:
  yy                              open the window
  yy -p "prompt"                  ask once and print the answer
  yy -p -                         read the prompt from stdin
  yy -p "prompt" --json           print one JSON event per line
  yy -c -p "prompt"               continue the most recent chat
  yy --version                    print the build version
  yy mcp ...                      manage MCP servers or serve yy's tools (yy mcp help)
  yy skill ...                    list, add or remove skills (yy skill help)
`

var errNotHeadless = errors.New("not a headless invocation")

// headlessOpts is what the command line asked for.
type headlessOpts struct {
	prompt    string
	hasPrompt bool
	json      bool
	cont      bool
}

// headlessArgs reports whether the arguments ask for the headless entry.
func headlessArgs(args []string) bool {
	for _, a := range args {
		switch {
		case a == "-p", a == "--print", a == "--json", a == "-c", a == "--continue":
			return true
		case strings.HasPrefix(a, "-p="), strings.HasPrefix(a, "--print="):
			return true
		}
	}
	return false
}

// parseHeadless reads the headless flags. It returns errNotHeadless when no
// headless flag is present, so the window opens as usual.
func parseHeadless(args []string) (headlessOpts, error) {
	var o headlessOpts
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--print":
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s needs a prompt", a)
			}
			i++
			o.prompt = args[i]
			o.hasPrompt = true
		case strings.HasPrefix(a, "-p="):
			o.prompt = strings.TrimPrefix(a, "-p=")
			o.hasPrompt = true
		case strings.HasPrefix(a, "--print="):
			o.prompt = strings.TrimPrefix(a, "--print=")
			o.hasPrompt = true
		case a == "--json":
			o.json = true
		case a == "-c" || a == "--continue":
			o.cont = true
		default:
			return o, fmt.Errorf("unknown argument %q", a)
		}
	}
	if !o.hasPrompt {
		if o.json || o.cont {
			return o, fmt.Errorf("--json and -c need -p")
		}
		return o, errNotHeadless
	}
	return o, nil
}

// runHeadless is the command line entry. It returns the process exit code, or
// -1 when the arguments are for the window.
func runHeadless(args []string, stdin io.Reader, stdout, stderr io.Writer, cfg config) int {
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
		fmt.Fprintln(stderr, "yy: warning: audit log failed its integrity check: "+err.Error())
	}
	prompt := o.prompt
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
			if a.hasTranscript(c) {
				a.cur = c
				a.active.Set(c.id)
				a.projID.Set(c.proj)
				return c
			}
		}
	}
	a.convSeq++
	c := &conversation{
		id:      a.convSeq,
		sid:     newSessionID(a.convSeq),
		title:   ui.NewSignal("New chat"),
		began:   time.Now(),
		running: ui.NewSignal(false),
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
	emit := newHeadlessEmitter(o.json, stdout, stderr)
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return emit.fail("No API key set. Add one to the yy config first.")
	}
	c := a.headlessConversation(o.cont)
	if c == nil {
		return emit.fail("Could not open a chat.")
	}
	store := a.ensureStore(c)
	if store == nil {
		return emit.fail(storeErrorText(c, "Could not open the chat's transcript folder."))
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
			emit.text(delta)
		},
		resetText: func() {
			full.Reset()
			emit.resetText()
		},
		step:    func(callID, lead, strong, tail string) { emit.step(callID, lead, strong, tail) },
		endStep: func(callID string) { emit.endStep(callID) },
	}
	// Headless runs cannot ask: a call that needs approval is refused, and
	// the model sees why.
	ask := func(_ context.Context, call approval.Call) approval.Answer {
		emit.approval(call)
		return approval.AnswerDeny
	}
	began := time.Now()
	applog.Printf("headless run (model %s, prompt %d chars)", a.cfg.Model, len(prompt))
	if err := a.runCore(ctx, store, c.id, text, nil, began, sink, ask); err != nil {
		return emit.fail(err.Error())
	}
	emit.result(full.String(), store.MetaCopy(), time.Since(began))
	return 0
}

// headlessEmitter writes the answer as plain text, or as one JSON object per
// line when --json is on. Its methods are safe from any goroutine.
type headlessEmitter struct {
	mu        sync.Mutex
	asJSON    bool
	enc       *json.Encoder
	out       io.Writer
	err       io.Writer
	wroteText bool
	last      byte
}

func newHeadlessEmitter(asJSON bool, out, errw io.Writer) *headlessEmitter {
	e := &headlessEmitter{asJSON: asJSON, out: out, err: errw}
	if asJSON {
		e.enc = json.NewEncoder(out)
	}
	return e
}

// event writes one JSON event when --json is on.
func (e *headlessEmitter) event(ev map[string]any) {
	if !e.asJSON {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.enc.Encode(ev)
}

// text writes a piece of the answer's text.
func (e *headlessEmitter) text(delta string) {
	if delta == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.asJSON {
		_ = e.enc.Encode(map[string]any{"type": "text", "text": delta})
		return
	}
	_, _ = io.WriteString(e.out, delta)
	e.wroteText = true
	e.last = delta[len(delta)-1]
}

func (e *headlessEmitter) resetText() {
	e.event(map[string]any{"type": "reset"})
}

func (e *headlessEmitter) step(callID, lead, strong, tail string) {
	e.event(map[string]any{"type": "step", "call_id": callID, "lead": lead, "strong": strong, "tail": tail})
}

func (e *headlessEmitter) endStep(callID string) {
	e.event(map[string]any{"type": "step_end", "call_id": callID})
}

func (e *headlessEmitter) approval(call approval.Call) {
	e.event(map[string]any{"type": "approval", "call_id": call.CallID, "name": call.Name, "decision": "denied"})
}

func (e *headlessEmitter) result(text string, m transcript.Meta, elapsed time.Duration) {
	if e.asJSON {
		e.event(map[string]any{
			"type":           "result",
			"text":           text,
			"turns":          m.Turn,
			"cost_usd":       m.CostUSD,
			"cost_known":     m.CostKnown,
			"context_tokens": m.LastContextTokens,
			"input_tokens":   m.InputTokens,
			"output_tokens":  m.OutputTokens,
			"elapsed_s":      elapsed.Seconds(),
		})
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.wroteText && e.last != '\n' {
		_, _ = io.WriteString(e.out, "\n")
	}
}

// fail reports a run error and returns exit code 1.
func (e *headlessEmitter) fail(msg string) int {
	applog.Printf("headless run failed: %s", msg)
	if e.asJSON {
		e.event(map[string]any{"type": "error", "message": msg})
	} else {
		fmt.Fprintln(e.err, "yy: "+msg)
	}
	return 1
}
