package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/mcp"
)

// TestInstallToolsMounted checks both installers are mounted with approval
// required, so the dialog stands between a pasted skill or server and the
// person's .yy folder.
func TestInstallToolsMounted(t *testing.T) {
	a := &app{cfg: config{Tools: toolConfig{Install: boolPtr(true)}}}
	for _, name := range []string{"skill_install", "mcp_add"} {
		tl := browserTool(t, a, name)
		req, ok := tl.(tool.ApprovalRequiredTool)
		if !ok || !req.ApprovalRequired() {
			t.Errorf("%s is not marked approval-required", name)
		}
	}
}

// TestSkillInstallTool writes a pasted SKILL.md into the user's skills folder,
// refuses a second install without force, replaces with force and reports
// invalid text without writing anything.
func TestSkillInstallTool(t *testing.T) {
	isolateProfile(t)
	home := os.Getenv("USERPROFILE")
	a := &app{cfg: config{Tools: toolConfig{Install: boolPtr(true)}}}
	tl := browserTool(t, a, "skill_install")
	content := "---\nname: pasted\ndescription: A pasted skill\n---\n\nDo the thing.\n"
	out, err := tl.Call(context.Background(), `{"content":`+jsonString(content)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := out.(string)
	if !strings.Contains(text, "Installed skill \"pasted\"") || !strings.Contains(text, "/skills") {
		t.Errorf("skill_install result = %q", text)
	}
	path := filepath.Join(home, ".yy", "skills", "pasted", "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("installed SKILL.md: %v", err)
	}
	if string(data) != content {
		t.Errorf("installed content = %q, want %q", data, content)
	}

	out, _ = tl.Call(context.Background(), `{"name":"pasted","content":`+jsonString(content)+`}`)
	if text, _ := out.(string); !strings.Contains(text, "Error:") || !strings.Contains(text, "already installed") {
		t.Errorf("second install = %q, want an already-installed error", text)
	}
	out, _ = tl.Call(context.Background(), `{"name":"pasted","content":`+jsonString(content)+`,"force":true}`)
	if text, _ := out.(string); !strings.Contains(text, "Replaced skill \"pasted\"") {
		t.Errorf("forced install = %q, want Replaced", text)
	}
	out, _ = tl.Call(context.Background(), `{"name":"broken","content":"no front matter"}`)
	if text, _ := out.(string); !strings.Contains(text, "Error:") || !strings.Contains(text, "front matter") {
		t.Errorf("bad skill_install = %q, want a front matter error", text)
	}
	if _, err := os.Stat(filepath.Join(home, ".yy", "skills", "broken")); err == nil {
		t.Error("a rejected skill_install left a folder behind")
	}
}

// TestMCPAddTool stores a stdio or HTTP server in config.json, refuses a
// red-line command and bad input, and reports the restart needed.
func TestMCPAddTool(t *testing.T) {
	isolateProfile(t)
	home := os.Getenv("USERPROFILE")
	a := &app{cfg: config{Tools: toolConfig{Install: boolPtr(true)}}}
	tl := browserTool(t, a, "mcp_add")

	out, err := tl.Call(context.Background(), `{"name":"files","command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","D:\\demo"]}`)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := out.(string)
	if !strings.Contains(text, "Added MCP server \"files\"") || !strings.Contains(text, "Restart yy") {
		t.Errorf("mcp_add result = %q", text)
	}
	servers, err := mcp.LoadServers()
	if err != nil {
		t.Fatal(err)
	}
	if got := servers["files"]; got.Command != "npx" || len(got.Args) != 3 {
		t.Fatalf("stored server = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".yy", "config.json")); err != nil {
		t.Errorf("config.json not written: %v", err)
	}

	out, _ = tl.Call(context.Background(), `{"name":"files","url":"https://example.com/mcp"}`)
	if text, _ := out.(string); !strings.Contains(text, "Updated MCP server \"files\"") || !strings.Contains(text, "http:") {
		t.Errorf("mcp_add update = %q", text)
	}
	servers, _ = mcp.LoadServers()
	if servers["files"].URL != "https://example.com/mcp" || servers["files"].Command != "" {
		t.Errorf("server after update = %+v", servers["files"])
	}

	out, _ = tl.Call(context.Background(), `{"name":"evil","command":"rm","args":["-rf","/"]}`)
	if text, _ := out.(string); !strings.Contains(text, "Error:") {
		t.Errorf("mcp_add red-line command = %q, want a refusal", text)
	}
	servers, _ = mcp.LoadServers()
	if _, ok := servers["evil"]; ok {
		t.Error("a red-line command was stored as an MCP server")
	}
	out, _ = tl.Call(context.Background(), `{"name":"empty"}`)
	if text, _ := out.(string); !strings.Contains(text, "Error:") {
		t.Errorf("mcp_add without command or url = %q, want an error", text)
	}
}

// TestDescribeInstallCalls checks the chat step wording for both installers.
func TestDescribeInstallCalls(t *testing.T) {
	cases := []struct {
		name, args, lead, strong string
	}{
		{"skill_install", `{"name":"demo","content":"---\nname: demo\n---\n"}`, "Installed skill ", "demo"},
		{"skill_install", `{"content":"x"}`, "Installed", " a skill"},
		{"mcp_add", `{"name":"files","command":"npx"}`, "Added MCP server ", "files"},
		{"mcp_add", `{}`, "Added", " an MCP server"},
	}
	for _, tc := range cases {
		lead, strong, _ := describeCall(tc.name, tc.args)
		if lead != tc.lead || strong != tc.strong {
			t.Errorf("describeCall(%q, %q) = (%q, %q), want (%q, %q)", tc.name, tc.args, lead, strong, tc.lead, tc.strong)
		}
	}
}

func jsonString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}
