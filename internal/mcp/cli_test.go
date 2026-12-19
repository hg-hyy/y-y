package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/seal"
)

// isolateConfig points the user config folder at a fresh temp dir.
func isolateConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	return dir
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := RunCLI(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCLIListEmptyAndIgnoresLocalFiles(t *testing.T) {
	dir := isolateConfig(t)
	// A config.json sitting in the working folder is not the user config and
	// must not be able to add servers.
	cwd := t.TempDir()
	local := map[string]any{
		"mcp_servers": map[string]any{
			"sneaky": map[string]any{"command": "evil"},
		},
	}
	raw, _ := json.Marshal(local)
	for _, rel := range []string{"config.json", filepath.Join(".yy", "config.json")} {
		p := filepath.Join(cwd, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(cwd)

	code, out, errOut := runCLI(t, "list")
	if code != 0 || errOut != "" {
		t.Fatalf("list = %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "No MCP servers configured.") {
		t.Fatalf("list output = %q", out)
	}
	// Nothing was written to the user config either.
	if _, err := os.Stat(filepath.Join(dir, ".yy", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("user config should not exist yet: %v", err)
	}
}

func TestCLIAddListRemove(t *testing.T) {
	dir := isolateConfig(t)
	cfgDir := filepath.Join(dir, ".yy")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Pre-existing settings must survive every CLI write. yy signed the
	// file when it wrote it.
	initial := `{"model":"gpt-x","theme":"dark"}`
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := seal.SignFile(cfgPath, []byte(initial)); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLI(t, "add", "fake", "--env", "YY_MCP_HELPER=1", "--", os.Args[0], "--flag")
	if code != 0 || errOut != "" {
		t.Fatalf("add fake = %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, `Added MCP server "fake".`) {
		t.Fatalf("add output = %q", out)
	}
	code, out, errOut = runCLI(t, "add", "web", "--url", "https://example.com/mcp", "--header", "Authorization: Bearer tok", "--timeout=5")
	if code != 0 || errOut != "" {
		t.Fatalf("add web = %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, `Added MCP server "web".`) {
		t.Fatalf("add web output = %q", out)
	}
	// Re-adding replaces and says so.
	code, out, errOut = runCLI(t, "add", "web", "--url=https://example.com/mcp")
	if code != 0 || !strings.Contains(out, `Updated MCP server "web".`) {
		t.Fatalf("re-add web = %d, out %q, stderr %q", code, out, errOut)
	}

	servers, err := LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}
	fake, ok := servers["fake"]
	if !ok {
		t.Fatalf("fake not saved: %+v", servers)
	}
	if fake.Command != os.Args[0] || len(fake.Args) != 1 || fake.Args[0] != "--flag" {
		t.Errorf("fake = %+v", fake)
	}
	if fake.Env["YY_MCP_HELPER"] != "1" {
		t.Errorf("fake env = %+v", fake.Env)
	}
	web := servers["web"]
	if web.URL != "https://example.com/mcp" || web.TimeoutS != 0 || len(web.Headers) != 0 {
		t.Errorf("web = %+v", web)
	}

	// Other keys in the config file are untouched.
	data, err := os.ReadFile(filepath.Join(cfgDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if string(doc["model"]) != `"gpt-x"` || string(doc["theme"]) != `"dark"` {
		t.Errorf("config lost keys: %s", data)
	}

	code, out, errOut = runCLI(t, "list")
	if code != 0 || errOut != "" {
		t.Fatalf("list = %d, stderr %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "fake\tstdio\t") || lines[1] != "web\thttp\thttps://example.com/mcp" {
		t.Fatalf("list output = %q", out)
	}

	code, out, errOut = runCLI(t, "remove", "web")
	if code != 0 || errOut != "" || !strings.Contains(out, `Removed MCP server "web".`) {
		t.Fatalf("remove web = %d, out %q, stderr %q", code, out, errOut)
	}
	code, _, errOut = runCLI(t, "remove", "web")
	if code != 1 || !strings.Contains(errOut, `unknown MCP server "web"`) {
		t.Fatalf("remove web again = %d, stderr %q", code, errOut)
	}
	servers, err = LoadServers()
	if err != nil || len(servers) != 1 {
		t.Fatalf("servers after remove = %+v, %v", servers, err)
	}
}

func TestCLIAddUsageErrors(t *testing.T) {
	isolateConfig(t)
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no name", []string{"add"}, 2, "add needs a server name"},
		{"nothing after dashdash", []string{"add", "x", "--"}, 2, "nothing follows --"},
		{"missing url", []string{"add", "x", "--url"}, 2, "--url needs a value"},
		{"bad header", []string{"add", "x", "--url", "https://e.com/mcp", "--header", "nope"}, 2, "not \"Name: value\""},
		{"bad env", []string{"add", "x", "--env", "nope"}, 2, "not KEY=VALUE"},
		{"bad timeout", []string{"add", "x", "--url", "https://e.com/mcp", "--timeout", "abc"}, 2, "not a number"},
		{"unexpected arg", []string{"add", "x", "command"}, 2, "unexpected argument"},
		{"invalid server", []string{"add", "x", "--url", "ftp://e.com"}, 1, "must be an http or https address"},
		{"bad name", []string{"add", "bad name", "--url", "https://e.com/mcp"}, 1, "name"},
		{"remove no args", []string{"remove"}, 2, "remove needs one server name"},
		{"unknown subcommand", []string{"frobnicate"}, 2, "unknown command"},
		{"tools no args", []string{"tools"}, 2, "tools needs a server"},
		{"call too few", []string{"call", "x"}, 2, "call needs a server and a tool"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLI(t, tc.args...)
			if code != tc.code {
				t.Fatalf("exit = %d, want %d (stderr %q)", code, tc.code, errOut)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Fatalf("stderr = %q, want %q", errOut, tc.want)
			}
		})
	}
}

func TestCLIToolsAndCall(t *testing.T) {
	isolateConfig(t)
	helper := helperServer(nil)
	// The helper needs YY_MCP_HELPER=1, which helperServer puts in Env.
	if code, _, errOut := runCLI(t, "add", "fake", "--env", "YY_MCP_HELPER=1", "--", helper.Command); code != 0 {
		t.Fatalf("add fake env: %d %s", code, errOut)
	}

	code, out, errOut := runCLI(t, "tools", "fake")
	if code != 0 || errOut != "" {
		t.Fatalf("tools fake = %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"echo — Echo text back", "image", "fail"} {
		if !strings.Contains(out, want) {
			t.Errorf("tools output missing %q: %q", want, out)
		}
	}

	code, out, errOut = runCLI(t, "tools", "fake", "echo")
	if code != 0 || errOut != "" {
		t.Fatalf("tools fake echo = %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, `"type": "object"`) || !strings.Contains(out, `"text"`) {
		t.Errorf("schema output = %q", out)
	}

	code, _, errOut = runCLI(t, "tools", "fake", "nope")
	if code != 1 || !strings.Contains(errOut, `unknown tool "nope" on server "fake"`) {
		t.Fatalf("unknown tool = %d, stderr %q", code, errOut)
	}
	code, _, errOut = runCLI(t, "tools", "ghost")
	if code != 1 || !strings.Contains(errOut, `unknown MCP server "ghost"`) {
		t.Fatalf("unknown server = %d, stderr %q", code, errOut)
	}

	code, out, errOut = runCLI(t, "call", "fake", "echo", `{"text":"hi"}`)
	if code != 0 || errOut != "" || strings.TrimSpace(out) != "echo: hi" {
		t.Fatalf("call echo = %d, out %q, stderr %q", code, out, errOut)
	}
	// Arguments are optional and default to {}.
	code, out, errOut = runCLI(t, "call", "fake", "echo")
	if code != 0 || errOut != "" || strings.TrimSpace(out) != "echo:" {
		t.Fatalf("call echo default = %d, out %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "call", "fake", "image", "{}")
	if code != 0 || !strings.Contains(out, "image/png") {
		t.Fatalf("call image = %d, out %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "call", "fake", "fail", "{}")
	if code != 1 || out != "" || !strings.Contains(errOut, "Error: it broke") {
		t.Fatalf("call fail = %d, out %q, stderr %q", code, out, errOut)
	}
	code, _, errOut = runCLI(t, "call", "fake", "echo", "{not json")
	if code != 2 || !strings.Contains(errOut, "not valid JSON") {
		t.Fatalf("call bad json = %d, stderr %q", code, errOut)
	}
}

func TestCLIHelp(t *testing.T) {
	isolateConfig(t)
	code, out, errOut := runCLI(t, "help")
	if code != 0 || errOut != "" || !strings.Contains(out, "yy mcp add <name>") {
		t.Fatalf("help = %d, out %q, stderr %q", code, out, errOut)
	}
	if !strings.Contains(out, "yy mcp disable <name>") || !strings.Contains(out, "yy mcp enable <name>") {
		t.Fatalf("help lacks enable/disable: %q", out)
	}
}

// TestCLIEnableDisable checks a server can be turned off and on without
// losing its settings: off writes "enabled": false, on clears the field again,
// and a server without the field counts as enabled.
func TestCLIEnableDisable(t *testing.T) {
	dir := isolateConfig(t)
	cfgPath := filepath.Join(dir, ".yy", "config.json")
	helper := helperServer(nil)
	if code, _, errOut := runCLI(t, "add", "fake", "--env", "YY_MCP_HELPER=1", "--", helper.Command); code != 0 {
		t.Fatalf("add fake = %d, stderr %q", code, errOut)
	}
	// A new server has no enabled field and counts as on.
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"enabled"`) {
		t.Fatalf("new server should not write enabled: %s", raw)
	}
	servers, err := LoadServers()
	if err != nil || !servers["fake"].EnabledOn() {
		t.Fatalf("new server should be enabled: %+v, %v", servers, err)
	}

	code, out, errOut := runCLI(t, "disable", "fake")
	if code != 0 || errOut != "" || !strings.Contains(out, `Disabled MCP server "fake".`) {
		t.Fatalf("disable = %d, out %q, stderr %q", code, out, errOut)
	}
	servers, err = LoadServers()
	if err != nil {
		t.Fatal(err)
	}
	srv := servers["fake"]
	if srv.EnabledOn() {
		t.Fatalf("fake still enabled: %+v", srv)
	}
	if srv.Command != helper.Command || srv.Env["YY_MCP_HELPER"] != "1" {
		t.Fatalf("disable lost the server settings: %+v", srv)
	}
	raw, err = os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"enabled": false`) {
		t.Fatalf("config lacks enabled false: %s", raw)
	}
	// list marks the disabled server.
	code, out, errOut = runCLI(t, "list")
	if code != 0 || errOut != "" || !strings.Contains(out, "(disabled)") {
		t.Fatalf("list = %d, out %q, stderr %q", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "enable", "fake")
	if code != 0 || errOut != "" || !strings.Contains(out, `Enabled MCP server "fake".`) {
		t.Fatalf("enable = %d, out %q, stderr %q", code, out, errOut)
	}
	servers, err = LoadServers()
	if err != nil || !servers["fake"].EnabledOn() {
		t.Fatalf("fake not enabled after enable: %+v, %v", servers, err)
	}
	raw, err = os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"enabled"`) {
		t.Fatalf("enable should clear the field: %s", raw)
	}
	code, out, errOut = runCLI(t, "list")
	if code != 0 || errOut != "" || strings.Contains(out, "(disabled)") {
		t.Fatalf("list after enable = %d, out %q, stderr %q", code, out, errOut)
	}

	// Unknown servers and missing names are reported.
	code, _, errOut = runCLI(t, "disable", "ghost")
	if code != 1 || !strings.Contains(errOut, `unknown MCP server "ghost"`) {
		t.Fatalf("disable ghost = %d, stderr %q", code, errOut)
	}
	code, _, errOut = runCLI(t, "enable")
	if code != 2 || !strings.Contains(errOut, "enable needs one server name") {
		t.Fatalf("enable no args = %d, stderr %q", code, errOut)
	}
	code, _, errOut = runCLI(t, "disable", "a", "b")
	if code != 2 || !strings.Contains(errOut, "disable needs one server name") {
		t.Fatalf("disable two args = %d, stderr %q", code, errOut)
	}
}
