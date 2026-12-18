package approval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/sandbox"
	"yy/internal/seal"
)

// capsFixture is a hermetic home, workspace and temp folder for the
// capability and path-rule decisions.
type capsFixture struct {
	home, root, temp string
	ws               sandbox.WorkspaceInfo
}

func newCapsFixture(t *testing.T) capsFixture {
	t.Helper()
	home := t.TempDir()
	root := t.TempDir()
	temp := filepath.Join(home, "Temp")
	appData := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	for _, d := range []string{temp, appData, local, filepath.Join(home, ".yy", "workspace"), filepath.Join(root, ".git", "hooks")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", appData)
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", temp)
	return capsFixture{
		home: home, root: root, temp: temp,
		ws: sandbox.WorkspaceInfo{Root: root, Mode: sandbox.WorkspaceWrite},
	}
}

// TestToolCapsTable checks every tool declares the capabilities it has.
func TestToolCapsTable(t *testing.T) {
	cases := []struct {
		name string
		args string
		want Capability
	}{
		{"read_file", `{"path":"a.txt"}`, CapFSRead},
		{"rg", `{"pattern":"x"}`, CapFSRead},
		{"write_file", `{"path":"a.txt"}`, CapFSWrite},
		{"edit_file", `{"path":"a.txt"}`, CapFSWrite},
		{"bash", `{"command":"ls"}`, CapExec},
		{"bash", `{"command":"curl https://example.com"}`, CapExec | CapNet},
		{"bash_async", `{"command":"ls"}`, CapExec},
		{"bash_async", `{"command":"curl https://example.com"}`, CapExec | CapNet},
		{"fetch_url", `{"url":"https://example.com"}`, CapNet},
		{"web_search", `{"query":"go"}`, CapNet},
		{"browser_open", `{"url":"https://example.com"}`, CapNet},
		{"browser_snapshot", `{}`, CapNet},
		{"browser_screenshot", `{}`, CapScreen},
		{"browser_eval", `{"script":"1"}`, CapExec | CapNet},
		{"ssh", `{"host":"h","command":"ls"}`, CapExec | CapNet},
		{"ssh_file", `{"host":"h","op":"read","path":"/x"}`, CapFSRead | CapNet},
		{"ssh_file", `{"host":"h","op":"write","path":"/x"}`, CapFSWrite | CapNet},
		{"run_skill_script", `{"scriptName":"x"}`, CapExec},
		{"run_script", `{"script":"1"}`, CapExec},
		{"skill_install", `{"name":"x"}`, CapFSWrite | CapExec},
		{"mcp_add", `{"name":"x"}`, CapFSWrite | CapExec},
		{"desktop_mouse", `{"action":"move"}`, CapScreen},
		{"mcp__srv__tool", `{}`, CapExec | CapNet},
		{"calculate", `{"expression":"1+1"}`, 0},
		{"now", `{}`, 0},
		{"ask_user", `{"question":"q"}`, 0},
	}
	for _, tc := range cases {
		if got := ToolCaps(tc.name, tc.args); got != tc.want {
			t.Errorf("ToolCaps(%s) = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// pathArgs builds a JSON argument object with a properly escaped path.
func pathArgs(p string) string {
	raw, _ := json.Marshal(map[string]string{"path": p})
	return string(raw)
}

// TestDecideCallTable covers the tools against the four modes and the three
// path classes: inside the workspace, outside it, and yy's own folder.
func TestDecideCallTable(t *testing.T) {
	f := newCapsFixture(t)
	in := filepath.Join(f.root, "a.txt")
	out := filepath.Join(f.home, "outside.txt")
	yyCfg := filepath.Join(f.home, ".yy", "config.json")
	env := filepath.Join(f.root, ".env")
	hooks := filepath.Join(f.root, ".git", "hooks", "pre-commit")
	key := filepath.Join(f.home, ".ssh", "id_ed25519")
	cases := []struct {
		name string
		mode Mode
		tool string
		args string
		want Verdict
	}{
		// Reads: inside the workspace are always allowed; outside ask in the
		// stricter modes and never in auto or unsafe.
		{"read inside auto", Auto, "read_file", `{"path":"a.txt"}`, Allow},
		{"read inside network", Network, "read_file", `{"path":"a.txt"}`, Allow},
		{"read inside always", Always, "read_file", `{"path":"a.txt"}`, Allow},
		{"read inside unsafe", Unsafe, "read_file", `{"path":"a.txt"}`, Allow},
		{"read outside auto", Auto, "read_file", pathArgs(out), Allow},
		{"read outside network", Network, "read_file", pathArgs(out), Ask},
		{"read outside always", Always, "read_file", pathArgs(out), Ask},
		{"read outside unsafe", Unsafe, "read_file", pathArgs(out), Allow},

		// Writes: auto and unsafe run, network and always ask inside the
		// workspace; outside the workspace the rule table refuses.
		{"write inside auto", Auto, "write_file", `{"path":"a.txt"}`, Allow},
		{"write inside network", Network, "write_file", `{"path":"a.txt"}`, Ask},
		{"write inside always", Always, "write_file", `{"path":"a.txt"}`, Ask},
		{"write inside unsafe", Unsafe, "write_file", `{"path":"a.txt"}`, Allow},
		{"write outside auto", Auto, "write_file", pathArgs(out), Deny},
		{"write outside network", Network, "write_file", pathArgs(out), Deny},
		{"write outside always", Always, "write_file", pathArgs(out), Deny},
		{"write outside unsafe", Unsafe, "write_file", pathArgs(out), Allow},
		{"edit inside network", Network, "edit_file", `{"path":"a.txt"}`, Ask},
		{"write yy config auto", Auto, "write_file", pathArgs(yyCfg), Deny},
		{"write yy config unsafe", Unsafe, "write_file", pathArgs(yyCfg), Deny},
		{"write git hook network", Network, "write_file", pathArgs(hooks), Deny},
		{"write env auto", Auto, "write_file", pathArgs(env), Ask},
		{"write env network", Network, "write_file", pathArgs(env), Ask},
		{"write env unsafe", Unsafe, "write_file", pathArgs(env), Allow},
		{"read ssh key always", Always, "read_file", pathArgs(key), Deny},
		{"read ssh key unsafe", Unsafe, "read_file", pathArgs(key), Deny},

		// Commands: network and always ask, auto runs ordinary commands.
		{"bash auto", Auto, "bash", `{"command":"echo hi"}`, Allow},
		{"bash network", Network, "bash", `{"command":"echo hi"}`, Ask},
		{"bash always", Always, "bash", `{"command":"echo hi"}`, Ask},
		{"bash unsafe", Unsafe, "bash", `{"command":"echo hi"}`, Allow},
		{"bash curl network", Network, "bash", `{"command":"curl https://example.com"}`, Ask},
		{"bash red line auto", Auto, "bash", `{"command":"rm -rf /"}`, Deny},
		{"bash red line unsafe", Unsafe, "bash", `{"command":"rm -rf /"}`, Deny},
		{"bash_async auto", Auto, "bash_async", `{"command":"echo hi"}`, Allow},
		{"bash_async network", Network, "bash_async", `{"command":"echo hi"}`, Ask},
		{"bash_async always", Always, "bash_async", `{"command":"echo hi"}`, Ask},
		{"bash_async red line auto", Auto, "bash_async", `{"command":"rm -rf /"}`, Deny},

		// Network, screen and external tools.
		{"fetch auto", Auto, "fetch_url", `{"url":"https://example.com"}`, Allow},
		{"fetch network", Network, "fetch_url", `{"url":"https://example.com"}`, Ask},
		{"fetch always", Always, "fetch_url", `{"url":"https://example.com"}`, Ask},
		{"fetch unsafe", Unsafe, "fetch_url", `{"url":"https://example.com"}`, Allow},
		{"screenshot auto", Auto, "browser_screenshot", `{}`, Allow},
		{"screenshot network", Network, "browser_screenshot", `{}`, Ask},
		{"screenshot always", Always, "browser_screenshot", `{}`, Ask},
		{"browser eval auto", Auto, "browser_eval", `{"script":"1"}`, Ask},
		{"browser eval unsafe", Unsafe, "browser_eval", `{"script":"1"}`, Allow},
		{"desktop auto", Auto, "desktop_mouse", `{"action":"move"}`, Ask},
		{"desktop network", Network, "desktop_mouse", `{"action":"move"}`, Ask},
		{"desktop unsafe", Unsafe, "desktop_mouse", `{"action":"move"}`, Allow},
		{"ssh auto", Auto, "ssh", `{"host":"h","command":"ls"}`, Allow},
		{"ssh unsafe", Unsafe, "ssh", `{"host":"h","command":"ls"}`, Allow},
		{"ssh_file network", Network, "ssh_file", `{"host":"h","op":"read","path":"/x"}`, Ask},
		{"mcp auto", Auto, "mcp__srv__tool", `{}`, Ask},
		{"mcp network", Network, "mcp__srv__tool", `{}`, Ask},
		{"mcp unsafe", Unsafe, "mcp__srv__tool", `{}`, Allow},
		{"run script auto", Auto, "run_script", `{"script":"1"}`, Ask},
		{"run script unsafe", Unsafe, "run_script", `{"script":"1"}`, Allow},
		{"skill install network", Network, "skill_install", `{"name":"x"}`, Ask},
		{"mcp add always", Always, "mcp_add", `{"name":"x"}`, Ask},

		// Pure tools never ask.
		{"calculate always", Always, "calculate", `{"expression":"1+1"}`, Allow},
		{"now always", Always, "now", `{}`, Allow},
		{"ask user always", Always, "ask_user", `{"question":"q"}`, Allow},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := f.ws
			if tc.mode == Unsafe {
				ws.Mode = sandbox.Off
			}
			d := DecideCall(tc.mode, tc.tool, tc.args, ws)
			if d.Verdict != tc.want {
				t.Fatalf("DecideCall(%s, %s, %s) = %s (%s), want %s", tc.mode, tc.tool, tc.args, d.Verdict, d.Reason, tc.want)
			}
			if d.Verdict == Deny && d.Reason == "" {
				t.Errorf("deny carries no reason")
			}
		})
	}
	_ = in
}

// TestDecideCallPathRuleReason checks a path rule's ask carries the rule id
// and its note to the dialog.
func TestDecideCallPathRuleReason(t *testing.T) {
	f := newCapsFixture(t)
	d := DecideCall(Auto, "write_file", `{"path":".env"}`, f.ws)
	if d.Verdict != Ask || d.Reason == "" {
		t.Fatalf("write .env = %s (%q), want ask with a reason", d.Verdict, d.Reason)
	}
	for _, want := range []string{"floor-dotenv", "project secrets file"} {
		if !strings.Contains(d.Reason, want) {
			t.Errorf("reason %q does not name %q", d.Reason, want)
		}
	}
}

// TestDecideCallUserRuleAllow checks a user rule that allows a path is
// honored over the capability default, while the floor still holds.
func TestDecideCallUserRuleAllow(t *testing.T) {
	f := newCapsFixture(t)
	extra := filepath.Join(f.home, "data")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YY_CAPS_TEST_DIR", extra)
	rules := map[string]any{"rules": []map[string]string{
		{"id": "user-allow-data", "path": "%YY_CAPS_TEST_DIR%/**", "op": "write", "verdict": "allow"},
		{"id": "user-allow-yy", "path": "~/.yy/**", "op": "read", "verdict": "allow"},
	}}
	raw, _ := json.Marshal(rules)
	path := filepath.Join(f.home, ".yy", "sandbox_rules.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := seal.SignFile(path, raw); err != nil {
		t.Fatal(err)
	}
	args := pathArgs(filepath.Join(extra, "a.txt"))
	if d := DecideCall(Network, "write_file", args, f.ws); d.Verdict != Allow {
		t.Errorf("user rule allow in network = %s (%s), want allow", d.Verdict, d.Reason)
	}
	cfg := pathArgs(filepath.Join(f.home, ".yy", "config.json"))
	if d := DecideCall(Network, "read_file", cfg, f.ws); d.Verdict != Deny {
		t.Errorf("user rule over floor = %s, want deny", d.Verdict)
	}
}

// TestDecideCapsMetaAlwaysDenied checks CapMeta is refused in every mode.
func TestDecideCapsMetaAlwaysDenied(t *testing.T) {
	for _, m := range Modes {
		for _, caps := range []Capability{CapMeta, CapMeta | CapFSWrite | CapExec} {
			if d := DecideCaps(m, caps, "write_file", `{}`); d.Verdict != Deny {
				t.Errorf("%s: CapMeta (%s) = %s, want deny", m, caps, d.Verdict)
			}
		}
	}
}

// TestRememberKeyGranularity checks the call-level remember keys: bash by
// its whole normalized command line, files by path, network tools by host,
// and dynamic tools not at all.
func TestRememberKeyGranularity(t *testing.T) {
	a := RememberKey("bash", `{"command":"echo hi"}`)
	b := RememberKey("bash", `{"command":"echo again"}`)
	if a == "" || a == b {
		t.Errorf("bash keys = %q and %q, want different keys for different command lines", a, b)
	}
	if RememberKey("bash", `{"command":"echo  hi"}`) != a {
		t.Error("spacing changed the bash command key")
	}
	if c := RememberKey("bash", `{"command":"ls -la"}`); c == a {
		t.Errorf("ls key %q equals echo key %q", c, a)
	}
	if RememberKey("bash", `{"command":"rm -rf /"}`) != "" {
		t.Error("a dangerous command got a remember key")
	}
	// The background variant is remembered by its own command line, never
	// under the foreground bash key.
	bg := RememberKey("bash_async", `{"command":"echo hi"}`)
	if bg == "" || bg == a {
		t.Errorf("bash_async key = %q, want a key of its own (bash key %q)", bg, a)
	}
	if RememberKey("bash_async", `{"command":"echo  hi"}`) != bg {
		t.Error("spacing changed the bash_async command key")
	}
	if RememberKey("bash_async", `{"command":"echo again"}`) == bg {
		t.Error("two bash_async command lines got the same key")
	}
	if RememberKey("bash_async", `{"command":"rm -rf /"}`) != "" {
		t.Error("a dangerous background command got a remember key")
	}
	curlA := RememberKey("bash", `{"command":"curl https://a.example/x"}`)
	curlB := RememberKey("bash", `{"command":"curl https://b.example/y"}`)
	if curlA == "" || curlA == curlB {
		t.Errorf("network command keys = %q and %q, want different keys", curlA, curlB)
	}
	if RememberKey("write_file", `{"path":"a.txt"}`) != RememberKey("write_file", `{"path":"./a.txt"}`) {
		t.Error("the same file path got different keys")
	}
	if RememberKey("write_file", `{"path":"a.txt"}`) == RememberKey("write_file", `{"path":"b.txt"}`) {
		t.Error("two file paths got the same key")
	}
	if RememberKey("fetch_url", `{"url":"https://a.example/x"}`) != RememberKey("fetch_url", `{"url":"https://a.example/y"}`) {
		t.Error("one host got different keys")
	}
	if RememberKey("fetch_url", `{"url":"https://a.example"}`) == RememberKey("fetch_url", `{"url":"https://b.example"}`) {
		t.Error("two hosts got the same key")
	}
	if RememberKey("ssh", `{"host":"a","command":"ls"}`) == RememberKey("ssh", `{"host":"b","command":"ls"}`) {
		t.Error("two ssh hosts got the same key")
	}
	for _, name := range []string{"mcp__srv__tool", "run_script", "run_skill_script", "browser_eval", "skill_install", "mcp_add", "ssh_file", "desktop_mouse"} {
		if k := RememberKey(name, `{"script":"1"}`); k != "" {
			t.Errorf("RememberKey(%s) = %q, want empty", name, k)
		}
	}
}
