// run_script folds many small tool calls into one JavaScript program: the
// script reads files, searches, fetches pages and keeps intermediate values
// in a store, and only its printed output goes back to the model.
//
// The script has no file write, shell or desktop helper: the globals are read,
// search, fetch, store, load, print and console.log. Reading a path a sandbox
// rule asks about or refuses (a secrets file, an SSH key) fails inside the
// script rather than prompting, because a script cannot stop to ask. goja is
// a pure-Go interpreter, not a security boundary: the limits are the script
// size, the wall clock, the output size, the call stack and the store size.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"

	"yy/internal/sandbox"
)

const (
	// ScriptMaxBytes bounds the script source.
	ScriptMaxBytes = 64 * 1024
	// ScriptMaxOutput bounds the text returned to the model; the middle is
	// cut first, keeping the head and the tail.
	ScriptMaxOutput = 32 * 1024
	// scriptHardOutput stops a runaway script that keeps printing.
	scriptHardOutput = 1 << 20
	// ScriptTimeout is how long one script may run.
	ScriptTimeout = 30 * time.Second
	// scriptMaxStack bounds recursion.
	scriptMaxStack = 1024
	// scriptMaxValue bounds one stored value and one fetched page kept in
	// the store.
	scriptMaxValue = 256 * 1024
	// scriptMaxStore bounds the whole store folder.
	scriptMaxStore = 4 << 20
	// ScriptMaxStoreBytes is the exported cap for display (/doctor).
	ScriptMaxStoreBytes = scriptMaxStore
)

// ScriptEnv is what a script may touch: the workspace for reads and searches,
// a fetcher for URLs, and a folder for store/load.
type ScriptEnv struct {
	Workspace Workspace
	Fetch     func(ctx context.Context, url string) (string, error)
	StoreDir  string
	// SaveLongOutput, when set, is called with the complete printed output
	// and the capped view the model would see when the output is longer
	// than ScriptMaxOutput; it returns the result text to hand back, so the
	// app can save the full output under the chat's outputs folder and name
	// its path.
	SaveLongOutput func(full, out string) string
}

// ScriptInput is run_script's argument: one JavaScript program.
type ScriptInput struct {
	Script string `json:"script" jsonschema:"JavaScript using read, search, fetch, store, load, print"`
}

// RunScript runs one script and returns what it printed (and its last
// expression value). A timeout, a thrown exception or a refused read comes
// back as a structured error the model can read and retry around.
func RunScript(ctx context.Context, script string, env ScriptEnv) (string, error) {
	if strings.TrimSpace(script) == "" {
		return "", errors.New("the script is empty")
	}
	if len(script) > ScriptMaxBytes {
		return "", fmt.Errorf("the script is too long (%d bytes, max %d)", len(script), ScriptMaxBytes)
	}
	if err := env.Workspace.Err(); err != nil {
		return "", err
	}
	vm := goja.New()
	vm.SetMaxCallStackSize(scriptMaxStack)
	out := &scriptOut{}
	installScriptGlobals(ctx, vm, env, out)

	timer := time.AfterFunc(ScriptTimeout, func() {
		vm.Interrupt("script timed out after " + ScriptTimeout.String())
	})
	defer timer.Stop()
	stopCtx := context.AfterFunc(ctx, func() {
		vm.Interrupt("script cancelled")
	})
	defer stopCtx()

	val, err := runProtected(vm, script)
	if err != nil {
		return "", scriptError(err, ctx, out)
	}
	if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		out.line(scriptValueString(val))
	}
	text := out.String()
	if strings.TrimSpace(text) == "" {
		return "(the script printed nothing)", nil
	}
	full := strings.TrimRight(text, "\n")
	capped := TruncateMiddle(full, ScriptMaxOutput)
	if env.SaveLongOutput != nil && len([]rune(full)) > ScriptMaxOutput {
		return env.SaveLongOutput(full, capped), nil
	}
	return capped, nil
}

// runProtected runs the script and turns a Go panic into an error instead of
// taking the process down.
func runProtected(vm *goja.Runtime, script string) (val goja.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
				return
			}
			err = fmt.Errorf("script panic: %v", r)
		}
	}()
	return vm.RunString(script)
}

// scriptError turns an interpreter error into the sentence the model sees.
func scriptError(err error, ctx context.Context, out *scriptOut) error {
	var interrupted *goja.InterruptedError
	if errors.As(err, &interrupted) {
		if ctx.Err() != nil {
			return errors.New("script cancelled")
		}
		return fmt.Errorf("script stopped: %v", interrupted.Value())
	}
	var exception *goja.Exception
	if errors.As(err, &exception) {
		return fmt.Errorf("script error: %s", exception.Error())
	}
	return fmt.Errorf("script error: %v", err)
}

// scriptOut collects printed output up to a hard limit.
type scriptOut struct {
	mu       sync.Mutex
	b        strings.Builder
	overflow bool
}

func (o *scriptOut) line(s string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.b.Len()+len(s)+1 > scriptHardOutput {
		o.overflow = true
		return
	}
	o.b.WriteString(s)
	o.b.WriteByte('\n')
}

func (o *scriptOut) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// scriptValueString renders a JS value as text: strings as they are, objects
// and arrays as JSON, everything else through its string form.
func scriptValueString(v goja.Value) string {
	exp := v.Export()
	switch exp.(type) {
	case string:
		return v.String()
	case map[string]any, []any:
		if raw, err := json.Marshal(exp); err == nil {
			return string(raw)
		}
	}
	return v.String()
}

// installScriptGlobals puts the read-only helpers on the runtime.
func installScriptGlobals(ctx context.Context, vm *goja.Runtime, env ScriptEnv, out *scriptOut) {
	_ = vm.Set("read", func(p string, offset int, tail int) (string, error) {
		if err := scriptReadAllowed(env.Workspace, p); err != nil {
			return "", err
		}
		return env.Workspace.Read(p, offset, tail)
	})
	_ = vm.Set("search", func(pattern string, opts map[string]any) (string, error) {
		in := RGInput{Pattern: pattern}
		if opts != nil {
			in.Path = optString(opts, "path")
			in.Glob = optString(opts, "glob")
			in.IgnoreCase = optBool(opts, "ignoreCase")
			in.MaxResults = optInt(opts, "maxResults")
		}
		if strings.TrimSpace(in.Path) != "" {
			if err := scriptReadAllowed(env.Workspace, in.Path); err != nil {
				return "", err
			}
		}
		return env.Workspace.Search(ctx, in)
	})
	_ = vm.Set("fetch", func(rawURL string) (string, error) {
		if env.Fetch == nil {
			return "", errors.New("fetch is not available in this chat")
		}
		text, err := env.Fetch(ctx, rawURL)
		if err != nil {
			return "", err
		}
		return TruncateMiddle(text, scriptMaxValue), nil
	})
	_ = vm.Set("store", func(key string, value goja.Value) (bool, error) {
		return scriptStore(env.StoreDir, key, value)
	})
	_ = vm.Set("load", func(key string) (goja.Value, error) {
		raw, ok, err := scriptLoad(env.StoreDir, key)
		if err != nil || !ok {
			return goja.Undefined(), err
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return goja.Undefined(), fmt.Errorf("stored value %q is not valid JSON", key)
		}
		return vm.ToValue(v), nil
	})
	printFn := func(call goja.FunctionCall) goja.Value {
		parts := make([]string, 0, len(call.Arguments))
		for _, a := range call.Arguments {
			parts = append(parts, scriptValueString(a))
		}
		out.line(strings.Join(parts, " "))
		if out.overflow {
			// Stop a runaway script that keeps printing; the interrupt is
			// not catchable from JavaScript.
			vm.Interrupt(fmt.Sprintf("output limit exceeded (%d bytes)", scriptHardOutput))
		}
		return goja.Undefined()
	}
	_ = vm.Set("print", printFn)
	console := vm.NewObject()
	_ = console.Set("log", printFn)
	_ = vm.Set("console", console)
}

// scriptReadAllowed refuses a read a path rule asks about or denies: inside
// a script there is no dialog, so only a path the rules allow outright is
// readable.
func scriptReadAllowed(ws Workspace, p string) error {
	if ws.Unavailable != nil {
		return ws.Unavailable
	}
	if strings.TrimSpace(p) == "" {
		return errors.New("the path is empty")
	}
	d := sandbox.NewRuleset(ws.Root).DecideForMode(ws.Sandbox, sandbox.OpRead, p)
	if d.Verdict == sandbox.Allow {
		return nil
	}
	reason := d.RuleID
	if d.Reason != "" {
		reason += ": " + d.Reason
	}
	return fmt.Errorf("read %s is not allowed in a script (sandbox rule %s)", p, reason)
}

var scriptKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// scriptStorePath validates the key and returns the file it lives in.
func scriptStorePath(dir, key string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("store is not available in this chat")
	}
	if !scriptKeyRe.MatchString(key) {
		return "", fmt.Errorf("invalid store key %q: use letters, digits, dot, dash or underscore (max 64)", key)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("could not make the store folder: %v", err)
	}
	return filepath.Join(dir, key+".json"), nil
}

func scriptStore(dir, key string, value goja.Value) (bool, error) {
	path, err := scriptStorePath(dir, key)
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(value.Export())
	if err != nil {
		return false, fmt.Errorf("the value for %q cannot be stored as JSON: %v", key, err)
	}
	if len(raw) > scriptMaxValue {
		return false, fmt.Errorf("the value for %q is too large (%d bytes, max %d)", key, len(raw), scriptMaxValue)
	}
	if err := makeStoreRoom(dir, path, len(raw)); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return false, fmt.Errorf("could not store %q: %v", key, err)
	}
	return true, nil
}

// storeFile is one stored value, kept for the oldest-first eviction.
type storeFile struct {
	name string
	size int64
	mod  time.Time
}

// makeStoreRoom keeps the store folder under its cap: when writing add more
// bytes would pass scriptMaxStore, the oldest values (by write time, then
// name) are removed until the new one fits.
func makeStoreRoom(dir, path string, add int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	self := filepath.Base(path)
	var files []storeFile
	total := 0
	for _, e := range entries {
		if e.IsDir() || e.Name() == self {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, storeFile{name: e.Name(), size: info.Size(), mod: info.ModTime()})
		total += int(info.Size())
	}
	if total+add <= scriptMaxStore {
		return nil
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.Before(files[j].mod)
		}
		return files[i].name < files[j].name
	})
	for _, f := range files {
		if total+add <= scriptMaxStore {
			break
		}
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil {
			continue
		}
		total -= int(f.size)
	}
	if total+add > scriptMaxStore {
		return fmt.Errorf("the script store is full (%d bytes max)", scriptMaxStore)
	}
	return nil
}

// ScriptStoreUsage reports how many values and bytes a store folder (or the
// root of every chat's store) holds, for /doctor. A missing folder counts as
// empty.
func ScriptStoreUsage(dir string) (files int, bytes int64) {
	if strings.TrimSpace(dir) == "" {
		return 0, 0
	}
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes
}

func scriptLoad(dir, key string) ([]byte, bool, error) {
	path, err := scriptStorePath(dir, key)
	if err != nil {
		return nil, false, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("could not load %q: %v", key, err)
	}
	if info.Size() > scriptMaxValue {
		return nil, false, fmt.Errorf("the stored value %q is too large", key)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("could not load %q: %v", key, err)
	}
	return raw, true, nil
}

func optString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func optBool(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func optInt(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int64:
		return int(v)
	}
	return 0
}
