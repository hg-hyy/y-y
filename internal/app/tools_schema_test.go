package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/desktop"
	"yy/internal/toolsurface"
)

// TestToolSchemaBudget locks the tools' descriptions and JSON schemas: each
// description stays at two lines or less, and the whole schema stays within
// the recorded size so the tool list cannot quietly grow.
func TestToolSchemaBudget(t *testing.T) {
	a := &app{cfg: fullToolConfig()}
	list := a.tools()

	var wantNames []string
	for _, name := range toolsurface.Names() {
		if name == "request_tools" {
			// The MCP gateway mounts with a configured server, not with tools().
			continue
		}
		wantNames = append(wantNames, name)
	}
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
	budget := 15163 // 15163 measured without the desktop group, including the four library tools, open_artifact's yy.send note, fanout, ask_user's option objects and multi_select (1341, stage 5 P0-3), search_chats (1196, raised from 576 by B5's chat_id/from_turn/to_turn/include_context), the three background task tools, the three work-log tools and memory_write's source/provenance note (312, P0-6)
	if desktop.Supported() {
		budget = 18450 // 18450 measured, including the four library tools, open_artifact's yy.send note, fanout (599), ask_user's option objects and multi_select (2156, stage 5 P0-3), search_chats (1196, raised from 576 by B5), the nine desktop_* tools, the three background task tools, the three work-log tools and memory_write's source/provenance note (312, P0-6)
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
	a := &app{cfg: fullToolConfig()}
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
		{"search_chats", nil, []string{"query", "chat_id", "from_turn", "to_turn", "include_context", "include_tools", "include_side", "limit"}},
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
		{"memory_write", []string{"name", "description", "content"}, []string{"scope", "type", "source"}},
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
		{"ask_user", nil, []string{"question", "options", "multi_select", "questions"}},
		{"skill_install", []string{"content"}, []string{"name", "force"}},
		{"mcp_add", []string{"name"}, []string{"command", "args", "env", "url", "headers"}},
		{"research", []string{"question"}, nil},
		{"fanout", []string{"questions"}, []string{"max_chars_per"}},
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
