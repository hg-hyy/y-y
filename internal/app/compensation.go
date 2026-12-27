// Declared compensation for side-effecting tools outside the orchestrator:
// a tool the person declares in config.json can be undone when a later
// side-effecting call in the same turn fails. The compensating tool runs
// newest first with arguments rendered from the original call's arguments.
package app

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/applog"
)

// compensationTimeout bounds one compensating tool call. The call runs on a
// context that is not cancelled with the turn, so an undo still finishes
// after the person stops a run.
const compensationTimeout = 30 * time.Second

// compensationSpec declares how to undo a side-effecting tool call: Tool is
// the compensating tool, and Args is its arguments as a JSON template whose
// {{name}} placeholders are filled from the top-level fields of the original
// call's arguments. An empty Args passes the original arguments through.
type compensationSpec struct {
	Tool string `json:"tool"`
	Args string `json:"args,omitempty"`
}

// normalizeCompensations trims names and templates and drops entries without
// a tool to run.
func normalizeCompensations(in map[string]compensationSpec) map[string]compensationSpec {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]compensationSpec, len(in))
	for name, spec := range in {
		name = strings.TrimSpace(name)
		spec.Tool = strings.TrimSpace(spec.Tool)
		spec.Args = strings.TrimSpace(spec.Args)
		if name == "" || spec.Tool == "" {
			continue
		}
		out[name] = spec
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// compCaller is a tool the compensation runner can call directly.
type compCaller interface {
	Call(ctx context.Context, args string) (any, error)
}

// compRecord is one successful compensable call waiting to be undone.
type compRecord struct {
	tool     string
	callID   string
	compTool string
	args     string
}

// compState is the per-turn stack of compensable calls, newest last. It
// lives in the run's context, so the resilience middleware sees the same
// stack for every tool call of the turn.
type compState struct {
	mu    sync.Mutex
	stack []compRecord
}

func newCompState() *compState { return &compState{} }

type compKey struct{}

// withCompensations puts a turn's compensation stack in the context.
func withCompensations(ctx context.Context, st *compState) context.Context {
	return context.WithValue(ctx, compKey{}, st)
}

// compensationsFrom returns the turn's compensation stack, or nil.
func compensationsFrom(ctx context.Context) *compState {
	st, _ := ctx.Value(compKey{}).(*compState)
	return st
}

// recordCompensation pushes the undo of a successful compensable call onto
// the turn's stack. A tool without a declared compensation is ignored.
func (a *app) recordCompensation(ctx context.Context, name, callID, args string) {
	spec, ok := a.cfg.Compensations[name]
	if !ok || spec.Tool == "" {
		return
	}
	st := compensationsFrom(ctx)
	if st == nil {
		return
	}
	st.mu.Lock()
	st.stack = append(st.stack, compRecord{
		tool:     name,
		callID:   callID,
		compTool: spec.Tool,
		args:     renderCompensationArgs(spec.Args, args),
	})
	st.mu.Unlock()
}

// runCompensations undoes, newest first, the compensable calls recorded in
// the turn after a side-effecting call failed, and clears the stack. It
// returns a short harness note for the model when any undo ran or failed.
func (a *app) runCompensations(ctx context.Context, failedTool string) string {
	st := compensationsFrom(ctx)
	if st == nil {
		return ""
	}
	st.mu.Lock()
	stack := st.stack
	st.stack = nil
	st.mu.Unlock()
	if len(stack) == 0 {
		return ""
	}
	base := context.WithoutCancel(ctx)
	var done, errs []string
	for i := len(stack) - 1; i >= 0; i-- {
		rec := stack[i]
		caller := a.findCompensationTool(rec.compTool)
		if caller == nil {
			applog.Printf("compensation for %s call %s: tool %s not available", rec.tool, rec.callID, rec.compTool)
			errs = append(errs, rec.compTool+": tool not available")
			continue
		}
		compCtx, cancel := context.WithTimeout(base, compensationTimeout)
		res, err := caller.Call(compCtx, rec.args)
		cancel()
		text := toolResultText(res, err)
		if err != nil || isFailure(text) {
			applog.Printf("compensation for %s call %s failed (%s): %s", rec.tool, rec.callID, rec.compTool, brief(text))
			errs = append(errs, rec.compTool+": "+brief(text))
			continue
		}
		applog.Printf("compensated %s call %s with %s", rec.tool, rec.callID, rec.compTool)
		done = append(done, rec.compTool)
	}
	var note string
	if len(done) > 0 {
		note += "\n[harness] " + failedTool + " failed; rolled back earlier action(s) in reverse order with: " + strings.Join(done, ", ") + "."
	}
	if len(errs) > 0 {
		note += "\n[harness] compensation failed for: " + strings.Join(errs, "; ") + "."
	}
	return note
}

// findCompensationTool resolves the tool a compensation names: the test
// override when set, else the app's built-in and MCP tools.
func (a *app) findCompensationTool(name string) compCaller {
	if a.compTool != nil {
		if c := a.compTool(name); c != nil {
			return c
		}
	}
	for _, t := range a.tools() {
		if ft, ok := t.(tool.FuncTool); ok && ft.Name() == name {
			return ft
		}
	}
	if a.model != nil {
		if c := a.model.findMCPTool(name); c != nil {
			return c
		}
	}
	return nil
}

// placeholderRe matches a {{name}} placeholder left after substitution.
var placeholderRe = regexp.MustCompile(`\{\{[^{}]*\}\}`)

// renderCompensationArgs fills {{name}} placeholders in tmpl with the
// top-level fields of the original call's JSON arguments. An empty tmpl
// passes the original arguments through unchanged. A string value is
// JSON-escaped so it fits inside a JSON string; numbers, booleans, objects
// and arrays are inserted as compact JSON. A placeholder with no matching
// field becomes empty.
func renderCompensationArgs(tmpl, orig string) string {
	tmpl = strings.TrimSpace(tmpl)
	if tmpl == "" {
		orig = strings.TrimSpace(orig)
		if orig == "" {
			return "{}"
		}
		return orig
	}
	var fields map[string]any
	dec := json.NewDecoder(strings.NewReader(orig))
	dec.UseNumber()
	if err := dec.Decode(&fields); err != nil {
		fields = nil
	}
	out := tmpl
	for name, v := range fields {
		out = strings.ReplaceAll(out, "{{"+name+"}}", compensationValue(v))
	}
	return placeholderRe.ReplaceAllString(out, "")
}

// compensationValue renders one argument value for a compensation template.
func compensationValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		b, err := json.Marshal(x)
		if err != nil || len(b) < 2 {
			return ""
		}
		return string(b[1 : len(b)-1])
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

// findMCPTool returns the current agent's MCP tool named name, or nil.
func (m *model) findMCPTool(name string) compCaller {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.mcpTools {
		if ft, ok := t.(tool.FuncTool); ok && ft.Name() == name {
			return ft
		}
	}
	return nil
}
