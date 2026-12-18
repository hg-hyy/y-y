package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/desktop"
)

// TestToolSchemaBudget locks the tools' descriptions and JSON schemas: each
// description stays at two lines or less, and the whole schema stays within
// the recorded size so the tool list cannot quietly grow.
func TestToolSchemaBudget(t *testing.T) {
	a := &app{cfg: config{}}
	list := a.tools()

	wantNames := []string{
		"read_file", "write_file", "edit_file", "bash", "calculate", "rg",
		"fetch_url", "web_search",
		"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval",
	}
	if desktop.Supported() {
		wantNames = append(wantNames, "desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard",
			"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs")
	}
	wantNames = append(wantNames, "run_script",
		"memory_read", "memory_search", "memory_list", "memory_write", "memory_delete",
		"worklog_search", "worklog_read", "worklog_write",
		"now", "ssh", "ssh_file", "ask_user", "skill_install", "mcp_add", "research",
		"bash_async", "task_status", "task_stop")
	if len(list) != len(wantNames) {
		t.Fatalf("got %d tools, want %d", len(list), len(wantNames))
	}
	total := 0
	perTool := map[string]int{}
	for i, tl := range list {
		st, ok := tl.(tool.SchemaTool)
		if !ok {
			t.Fatalf("%s has no schema", wantNames[i])
		}
		name, desc := tl.Name(), tl.Description()
		if name != wantNames[i] {
			t.Errorf("tool %d is %q, want %q", i, name, wantNames[i])
		}
		lines := strings.Split(strings.TrimRight(desc, "\n"), "\n")
		if len(lines) > 2 {
			t.Errorf("%s description has %d lines, want at most 2: %q", name, len(lines), desc)
		}
		if strings.TrimSpace(desc) == "" {
			t.Errorf("%s has no description", name)
		}
		schema, err := json.Marshal(st.Schema())
		if err != nil {
			t.Fatalf("%s schema does not marshal: %v", name, err)
		}
		perTool[name] = len(schema) + len(desc)
		total += perTool[name]
	}
	// The budget: descriptions plus schemas, all tools together. Raise it on
	// purpose when a tool really needs more words.
	budget := 9450 // 9429 measured, including the three background task tools and the three work-log tools
	if desktop.Supported() {
		budget = 12800 // 12716 measured, including the nine desktop_* tools, the three background task tools and the three work-log tools
	}
	if total > budget {
		t.Fatalf("tool schema total = %d characters, over the %d budget: %v", total, budget, perTool)
	}
	t.Logf("tool schema sizes: %v total=%d", perTool, total)
}

// TestFetchURLIsOptional checks tools.web=false drops fetch_url and its line
// from the instructions, while the default keeps both.
func TestFetchURLIsOptional(t *testing.T) {
	off := false
	disabled := &app{cfg: config{Tools: toolConfig{Web: &off}}}
	for _, tl := range disabled.tools() {
		if tl.Name() == "fetch_url" {
			t.Fatal("fetch_url is registered with tools.web=false")
		}
	}
	if strings.Contains(disabled.instructions(`C:\tmp\transcript.json`), "fetch_url") {
		t.Error("the instructions mention fetch_url when tools.web=false")
	}

	enabled := &app{cfg: config{}}
	found := false
	for _, tl := range enabled.tools() {
		if tl.Name() == "fetch_url" {
			found = true
		}
	}
	if !found {
		t.Fatal("fetch_url is not registered by default")
	}
	if !strings.Contains(enabled.instructions(`C:\tmp\transcript.json`), "fetch_url") {
		t.Error("the instructions do not mention fetch_url by default")
	}
}

// TestToolSchemasMarkRequiredFields checks the argument shapes the model sees.
func TestToolSchemasMarkRequiredFields(t *testing.T) {
	a := &app{cfg: config{}}
	cases := []struct {
		tool     string
		required []string
		optional []string
	}{
		{"read_file", []string{"path"}, []string{"offset", "tail"}},
		{"write_file", []string{"path", "content"}, nil},
		{"edit_file", []string{"path", "old_text", "new_text"}, []string{"replace_all"}},
		{"bash", []string{"command"}, []string{"timeout_s", "description"}},
		{"rg", []string{"pattern"}, []string{"path", "glob", "ignore_case", "max_results"}},
		{"web_search", []string{"query"}, []string{"max_results"}},
		{"ssh", []string{"host", "command"}, []string{"port", "identity_file", "timeout_s"}},
		{"ssh_file", []string{"host", "op", "path"}, []string{"content", "offset", "identity_file"}},
		{"browser_open", []string{"url"}, nil},
		{"browser_snapshot", nil, []string{"max_chars"}},
		{"browser_screenshot", nil, nil},
		{"browser_click", nil, []string{"ref", "selector"}},
		{"browser_type", []string{"text"}, []string{"ref", "selector", "submit"}},
		{"browser_eval", []string{"script"}, nil},
		{"run_script", []string{"script"}, nil},
		{"memory_read", []string{"name"}, []string{"scope"}},
		{"memory_search", []string{"query"}, []string{"scope"}},
		{"memory_list", nil, []string{"scope"}},
		{"memory_write", []string{"name", "description", "content"}, []string{"scope", "type"}},
		{"memory_delete", []string{"name"}, []string{"scope"}},
		{"worklog_write", []string{"task", "result"}, []string{"decisions", "dead_ends", "environment", "open", "cost"}},
		{"worklog_search", []string{"query"}, []string{"limit"}},
		{"worklog_read", nil, []string{"day"}},
		{"desktop_screenshot", nil, nil},
		{"desktop_windows", nil, nil},
		{"desktop_focus", []string{"id"}, nil},
		{"desktop_mouse", []string{"action"}, []string{"x", "y", "button", "count", "amount"}},
		{"desktop_keyboard", []string{"action"}, []string{"text", "keys"}},
		{"desktop_uia", []string{"action"}, []string{"window", "ref", "name", "text", "max_elements", "depth", "timeout_ms"}},
		{"desktop_window", []string{"action"}, []string{"id", "x", "y", "w", "h"}},
		{"desktop_clipboard", []string{"action"}, []string{"text"}},
		{"desktop_procs", []string{"action"}, []string{"pid", "name", "limit"}},
		{"now", nil, nil},
		{"ask_user", []string{"question"}, []string{"options"}},
		{"skill_install", []string{"content"}, []string{"name", "force"}},
		{"mcp_add", []string{"name"}, []string{"command", "args", "env", "url", "headers"}},
		{"research", []string{"question"}, nil},
		{"bash_async", []string{"command"}, []string{"timeout_s", "description"}},
		{"task_status", nil, []string{"id"}},
		{"task_stop", []string{"id"}, nil},
	}
	byName := map[string]tool.Tool{}
	for _, tl := range a.tools() {
		byName[tl.Name()] = tl
	}
	for _, tc := range cases {
		st, ok := byName[tc.tool].(tool.SchemaTool)
		if !ok {
			t.Fatalf("%s has no schema", tc.tool)
		}
		raw, err := json.Marshal(st.Schema())
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		for _, name := range tc.required {
			if _, ok := schema.Properties[name]; !ok {
				t.Errorf("%s: no property %q", tc.tool, name)
			}
			if !containsString(schema.Required, name) {
				t.Errorf("%s: %q should be required (required=%v)", tc.tool, name, schema.Required)
			}
		}
		for _, name := range tc.optional {
			if _, ok := schema.Properties[name]; !ok {
				t.Errorf("%s: no property %q", tc.tool, name)
			}
			if containsString(schema.Required, name) {
				t.Errorf("%s: %q should be optional (required=%v)", tc.tool, name, schema.Required)
			}
		}
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
