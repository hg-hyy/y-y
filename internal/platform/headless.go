package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/transcript"
)

// HeadlessUsage is what an argument mistake prints to stderr.
const HeadlessUsage = `Usage:
  yy                              open the window
  yy -p "prompt"                  ask once and print the answer
  yy -p -                         read the prompt from stdin
  yy -p "prompt" --json           print one JSON event per line
  yy -c -p "prompt"               continue the most recent chat
  yy --version                    print the build version
  yy mcp ...                      manage MCP servers or serve yy's tools (yy mcp help)
  yy skill ...                    list, add or remove skills (yy skill help)
`

// ErrNotHeadless says no headless flag was present, so the window opens as
// usual.
var ErrNotHeadless = errors.New("not a headless invocation")

// HeadlessOpts is what the command line asked for.
type HeadlessOpts struct {
	Prompt    string
	HasPrompt bool
	JSON      bool
	Cont      bool
}

// HeadlessArgs reports whether the arguments ask for the headless entry.
func HeadlessArgs(args []string) bool {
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

// ParseHeadless reads the headless flags. It returns ErrNotHeadless when no
// headless flag is present, so the window opens as usual.
func ParseHeadless(args []string) (HeadlessOpts, error) {
	var o HeadlessOpts
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--print":
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s needs a prompt", a)
			}
			i++
			o.Prompt = args[i]
			o.HasPrompt = true
		case strings.HasPrefix(a, "-p="):
			o.Prompt = strings.TrimPrefix(a, "-p=")
			o.HasPrompt = true
		case strings.HasPrefix(a, "--print="):
			o.Prompt = strings.TrimPrefix(a, "--print=")
			o.HasPrompt = true
		case a == "--json":
			o.JSON = true
		case a == "-c" || a == "--continue":
			o.Cont = true
		default:
			return o, fmt.Errorf("unknown argument %q", a)
		}
	}
	if !o.HasPrompt {
		if o.JSON || o.Cont {
			return o, fmt.Errorf("--json and -c need -p")
		}
		return o, ErrNotHeadless
	}
	return o, nil
}

// HeadlessEmitter writes the answer as plain text, or as one JSON object
// per line when --json is on. Its methods are safe from any goroutine.
type HeadlessEmitter struct {
	mu        sync.Mutex
	asJSON    bool
	enc       *json.Encoder
	out       io.Writer
	err       io.Writer
	wroteText bool
	last      byte
}

// NewHeadlessEmitter makes an emitter for the headless entry.
func NewHeadlessEmitter(asJSON bool, out, errw io.Writer) *HeadlessEmitter {
	e := &HeadlessEmitter{asJSON: asJSON, out: out, err: errw}
	if asJSON {
		e.enc = json.NewEncoder(out)
	}
	return e
}

// event writes one JSON event when --json is on.
func (e *HeadlessEmitter) event(ev map[string]any) {
	if !e.asJSON {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.enc.Encode(ev)
}

// Text writes a piece of the answer's text.
func (e *HeadlessEmitter) Text(delta string) {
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

// ResetText tells a JSON reader the answer text starts over.
func (e *HeadlessEmitter) ResetText() {
	e.event(map[string]any{"type": "reset"})
}

// Step writes one tool step line or event.
func (e *HeadlessEmitter) Step(callID, lead, strong, tail string) {
	e.event(map[string]any{"type": "step", "call_id": callID, "lead": lead, "strong": strong, "tail": tail})
}

// EndStep writes the end of a tool step.
func (e *HeadlessEmitter) EndStep(callID string) {
	e.event(map[string]any{"type": "step_end", "call_id": callID})
}

// Approval reports a call that needed approval and was denied.
func (e *HeadlessEmitter) Approval(call approval.Call) {
	e.event(map[string]any{"type": "approval", "call_id": call.CallID, "name": call.Name, "decision": "denied"})
}

// Result writes the final answer and its metadata.
func (e *HeadlessEmitter) Result(text string, m transcript.Meta, elapsed time.Duration) {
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

// Fail reports a run error and returns exit code 1.
func (e *HeadlessEmitter) Fail(msg string) int {
	applog.Printf("headless run failed: %s", msg)
	if e.asJSON {
		e.event(map[string]any{"type": "error", "message": msg})
	} else {
		fmt.Fprintln(e.err, "yy: "+msg)
	}
	return 1
}
