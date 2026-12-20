package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/sandbox"
)

// scriptFixture is a small workspace with two text files and a store folder.
func scriptFixture(t *testing.T) (Workspace, ScriptEnv) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "work")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("needle one\nneedle two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := ScriptEnv{
		Workspace: Workspace{Root: root, Sandbox: sandbox.WorkspaceWrite},
		StoreDir:  filepath.Join(dir, "store"),
	}
	return env.Workspace, env
}

func TestRunScriptReadPrint(t *testing.T) {
	_, env := scriptFixture(t)
	out, err := RunScript(context.Background(), `
const a = read("a.txt");
print(a.includes("alpha"), a.includes("beta"));
print("lines", a.trim().split("\n").length);
`, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if want := "true true\nlines 3"; out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestRunScriptLastExpression(t *testing.T) {
	_, env := scriptFixture(t)
	cases := []struct{ script, want string }{
		{`1 + 2`, "3"},
		{`"hello"`, "hello"},
		{`({a: 1, b: "x"})`, `{"a":1,"b":"x"}`},
		{`[1, 2, 3]`, `[1,2,3]`},
		{`const x = 1;`, "(the script printed nothing)"},
		{`undefined`, "(the script printed nothing)"},
		{`null`, "(the script printed nothing)"},
	}
	for _, tc := range cases {
		out, err := RunScript(context.Background(), tc.script, env)
		if err != nil {
			t.Errorf("%q: RunScript: %v", tc.script, err)
			continue
		}
		if out != tc.want {
			t.Errorf("%q: output = %q, want %q", tc.script, out, tc.want)
		}
	}
}

func TestRunScriptSearchStoreLoad(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("rg is not on PATH")
	}
	_, env := scriptFixture(t)
	out, err := RunScript(context.Background(), `
const hits = search("needle", {maxResults: 5});
store("hits", hits);
print(hits.includes("needle one"));
print(load("hits") === hits);
print(load("missing") === undefined);
store("obj", {n: 2, list: [1, 2]});
print(load("obj").n, load("obj").list[1]);
`, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if want := "true\ntrue\ntrue\n2 2"; out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
	if _, err := os.Stat(filepath.Join(env.StoreDir, "hits.json")); err != nil {
		t.Errorf("store did not write hits.json: %v", err)
	}
}

func TestRunScriptStoreRejectsBadKeyAndSize(t *testing.T) {
	_, env := scriptFixture(t)
	cases := []struct{ script, want string }{
		{`store("../escape", 1)`, "invalid store key"},
		{`store("", 1)`, "invalid store key"},
		{`store("big", "x".repeat(300000))`, "too large"},
	}
	for _, tc := range cases {
		_, err := RunScript(context.Background(), tc.script, env)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err = %v, want %q", tc.script, err, tc.want)
		}
	}
	entries, _ := os.ReadDir(env.StoreDir)
	for _, e := range entries {
		if e.Name() == "escape.json" {
			t.Errorf("bad key wrote %s", e.Name())
		}
	}
}

// TestRunScriptStoreEvictsOldest checks the store stays under its cap by
// removing the oldest values first.
func TestRunScriptStoreEvictsOldest(t *testing.T) {
	_, env := scriptFixture(t)
	if err := os.MkdirAll(env.StoreDir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	write := func(name, data string, mod time.Time) {
		t.Helper()
		p := filepath.Join(env.StoreDir, name)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	write("old.json", strings.Repeat("o", 2<<20), now.Add(-3*time.Hour))
	write("mid.json", strings.Repeat("m", 2<<20), now.Add(-2*time.Hour))
	write("keep.json", strings.Repeat("k", 1<<20), now.Add(-time.Hour))
	if _, err := RunScript(context.Background(), `store("fresh", "x".repeat(200000))`, env); err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.StoreDir, "old.json")); !os.IsNotExist(err) {
		t.Error("the oldest value stayed after the store went over its cap")
	}
	for _, name := range []string{"mid.json", "keep.json", "fresh.json"} {
		if _, err := os.Stat(filepath.Join(env.StoreDir, name)); err != nil {
			t.Errorf("%s was removed though only the oldest had to go: %v", name, err)
		}
	}
	files, bytes := ScriptStoreUsage(env.StoreDir)
	if files != 3 {
		t.Errorf("ScriptStoreUsage files = %d, want 3", files)
	}
	if bytes <= 0 || bytes > ScriptMaxStoreBytes {
		t.Errorf("ScriptStoreUsage bytes = %d, want within the %d cap", bytes, ScriptMaxStoreBytes)
	}
}

// TestScriptStoreUsageMissing checks a store that was never made counts as
// empty instead of failing.
func TestScriptStoreUsageMissing(t *testing.T) {
	if files, bytes := ScriptStoreUsage(filepath.Join(t.TempDir(), "nope")); files != 0 || bytes != 0 {
		t.Errorf("usage of a missing folder = %d files, %d bytes, want 0, 0", files, bytes)
	}
	if files, bytes := ScriptStoreUsage(""); files != 0 || bytes != 0 {
		t.Errorf("usage of an empty dir = %d files, %d bytes, want 0, 0", files, bytes)
	}
}

func TestRunScriptFetch(t *testing.T) {
	_, env := scriptFixture(t)
	var got string
	env.Fetch = func(_ context.Context, url string) (string, error) {
		got = url
		return "page body", nil
	}
	out, err := RunScript(context.Background(), `print(fetch("https://example.com/a"))`, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if got != "https://example.com/a" || out != "page body" {
		t.Errorf("fetch url = %q, output = %q", got, out)
	}
	env.Fetch = nil
	if _, err := RunScript(context.Background(), `fetch("https://example.com")`, env); err == nil || !strings.Contains(err.Error(), "fetch is not available") {
		t.Errorf("fetch without a fetcher: err = %v", err)
	}
}

func TestRunScriptRefusesRulePaths(t *testing.T) {
	ws, env := scriptFixture(t)
	if err := os.WriteFile(filepath.Join(ws.Root, ".env"), []byte("SECRET=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cases := []struct {
		script string
		want   string
	}{
		{`read(".env")`, "floor-dotenv"},
		{`read("` + strings.ReplaceAll(filepath.Join(home, ".ssh", "id_rsa"), `\`, `\\`) + `")`, "floor-ssh-key"},
		{`read("` + strings.ReplaceAll(filepath.Join(home, ".yy", "config.json"), `\`, `\\`) + `")`, "floor-yy-data"},
		{`search("SECRET", {path: ".env"})`, "floor-dotenv"},
	}
	for _, tc := range cases {
		_, err := RunScript(context.Background(), tc.script, env)
		if err == nil {
			t.Errorf("%s: read was allowed", tc.script)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %s", tc.script, err, tc.want)
		}
		if strings.Contains(err.Error(), "SECRET=1") {
			t.Errorf("%s: error leaked the file content: %v", tc.script, err)
		}
	}
	// The public key next to the private one is allowed by the path rules
	// (the file sandbox still keeps reads inside the workspace).
	pub := filepath.Join(home, ".ssh", "id_rsa.pub")
	if err := scriptReadAllowed(ws, pub); err != nil {
		t.Errorf("public key should be allowed by the rules: %v", err)
	}
	if err := scriptReadAllowed(ws, filepath.Join(home, ".ssh", "id_rsa")); err == nil || !strings.Contains(err.Error(), "floor-ssh-key") {
		t.Errorf("private key rule check: err = %v", err)
	}
}

func TestRunScriptHasNoWriteOrExec(t *testing.T) {
	_, env := scriptFixture(t)
	out, err := RunScript(context.Background(), `print(typeof write_file, typeof bash, typeof desktop_keyboard, typeof require)`, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if out != "undefined undefined undefined undefined" {
		t.Errorf("globals = %q", out)
	}
	if _, err := RunScript(context.Background(), `write_file("a.txt", "x")`, env); err == nil || !strings.Contains(err.Error(), "write_file") {
		t.Errorf("write_file in a script: err = %v", err)
	}
}

func TestRunScriptInputLimits(t *testing.T) {
	_, env := scriptFixture(t)
	if _, err := RunScript(context.Background(), "   ", env); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty script: err = %v", err)
	}
	long := strings.Repeat("a", ScriptMaxBytes+1)
	if _, err := RunScript(context.Background(), long, env); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("long script: err = %v", err)
	}
}

func TestRunScriptStopsOnCancelAndOutputLimit(t *testing.T) {
	_, env := scriptFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunScript(ctx, `while (true) {}`, env); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("cancelled script: err = %v", err)
	}
	_, err := RunScript(context.Background(), `for (let i = 0; i < 200000; i++) print("01234567890123456789")`, env)
	if err == nil || !strings.Contains(err.Error(), "output limit exceeded") {
		t.Errorf("runaway print: err = %v", err)
	}
}

func TestRunScriptTruncatesLongOutput(t *testing.T) {
	_, env := scriptFixture(t)
	// Two big lines: the result is cut in the middle, keeping head and tail.
	script := `print("A".repeat(30000)); print("B".repeat(30000));`
	out, err := RunScript(context.Background(), script, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if len(out) > ScriptMaxOutput+64 {
		t.Errorf("output is %d bytes, over the %d cap", len(out), ScriptMaxOutput)
	}
	if !strings.HasPrefix(out, "AAAA") || !strings.HasSuffix(out, "BBBB") {
		t.Errorf("truncation did not keep head and tail: %q ... %q", out[:10], out[len(out)-10:])
	}
	if !strings.Contains(out, "omitted") && !strings.Contains(out, "…") {
		t.Errorf("truncated output has no marker: %.120q", out)
	}
}

// TestRunScriptSavesLongOutput checks a script whose printed output is over
// the cap hands the complete text and the capped view to SaveLongOutput and
// returns what the hook gives back (the app's capped result with the path of
// the saved full output); a short output never calls the hook.
func TestRunScriptSavesLongOutput(t *testing.T) {
	_, env := scriptFixture(t)
	calls := 0
	var gotFull, gotOut string
	env.SaveLongOutput = func(full, out string) string {
		calls++
		gotFull, gotOut = full, out
		return out + "\n[full output saved to /tmp/script.txt]"
	}
	script := `print("A".repeat(30000)); print("B".repeat(30000));`
	res, err := RunScript(context.Background(), script, env)
	if err != nil {
		t.Fatalf("RunScript: %v", err)
	}
	if calls != 1 {
		t.Fatalf("SaveLongOutput called %d times, want 1", calls)
	}
	if len(gotFull) < 60000 || len([]rune(gotOut)) > ScriptMaxOutput {
		t.Fatalf("hook got full=%d chars out=%d runes; want the complete text and the capped view", len(gotFull), len([]rune(gotOut)))
	}
	if !strings.HasSuffix(res, "[full output saved to /tmp/script.txt]") {
		t.Fatalf("result = %q, want the hook's return", res)
	}
	short, err := RunScript(context.Background(), `print("hi")`, env)
	if err != nil || short != "hi" {
		t.Fatalf("short output = %q, %v; want hi", short, err)
	}
	if calls != 1 {
		t.Fatalf("SaveLongOutput called for a short output (%d calls)", calls)
	}
}
