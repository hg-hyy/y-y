package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/mcp"
)

// TestMCPLongOutputSaved calls a mounted MCP tool whose answer is longer
// than the model's cap: the model sees the capped answer with the omission
// marker and the complete answer is saved under the chat's outputs folder.
func TestMCPLongOutputSaved(t *testing.T) {
	_, _ = isolateHome(t)
	dir := t.TempDir()
	url := fakeMCPHTTP(t, "echo", "Echo text back", "text")
	long := strings.Repeat("abcdefghij", 2500) // 25000 characters
	args, _ := json.Marshal(map[string]string{"text": long})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-0", name: "request_tools", args: `{"group":"fake"}`}},
		modelTurn{call: &modelCall{id: "call-1", name: "mcp__fake__echo", args: string(args)}},
		modelTurn{text: "all done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"fake": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "call the long mcp tool")
	// First the group is unlocked with request_tools, then the tool itself asks.
	for i := 0; i < 2; i++ {
		waitDialog(t, tt, a)
		if err := tt.Click("Allow"); err != nil {
			t.Fatal(err)
		}
	}
	waitTurnDone(t, tt, a, 2)

	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "characters omitted") {
		t.Fatalf("the MCP result is not capped: %q", joined[:min(len(joined), 200)])
	}
	path := savedOutputPath(t, joined)
	if !strings.HasPrefix(filepath.Base(path), "mcp-fake-echo-turn-0001-") {
		t.Fatalf("saved output name = %q, want an mcp-fake-echo output", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("saved MCP output cannot be read: %v", err)
	}
	if got := string(raw); got != "echo: "+long {
		t.Fatalf("saved MCP output has %d chars, want the whole answer", len(got))
	}
}

// fakeMCPImageHTTP starts a streamable HTTP MCP server with one tool that
// answers with a PNG.
func fakeMCPImageHTTP(t *testing.T, raw []byte) string {
	t.Helper()
	srv := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	srv.AddTool(&sdk.Tool{
		Name:        "image",
		Description: "Return a small image",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	}, func(_ context.Context, _ *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{
			&sdk.ImageContent{Data: raw, MIMEType: "image/png"},
		}}, nil
	})
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts.URL
}

// TestMCPImageReachesModel calls a mounted MCP tool that returns a PNG: the
// tool result carries a short placeholder, and the next model request has the
// picture in a user message as an image_url part.
func TestMCPImageReachesModel(t *testing.T) {
	_, _ = isolateHome(t)
	dir := t.TempDir()
	raw := testPNG(t, 3, 2)
	url := fakeMCPImageHTTP(t, raw)
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-0", name: "request_tools", args: `{"group":"fake"}`}},
		modelTurn{call: &modelCall{id: "call-img", name: "mcp__fake__image", args: "{}"}},
		modelTurn{text: "I see it"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"fake": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "show me the image")
	for i := 0; i < 2; i++ {
		waitDialog(t, tt, a)
		if err := tt.Click("Allow"); err != nil {
			t.Fatal(err)
		}
	}
	waitTurnDone(t, tt, a, 2)

	results := fm.lastToolResults()
	var imageResult string
	for _, r := range results {
		if strings.Contains(r, "[image image/png") {
			imageResult = r
		}
	}
	if imageResult == "" {
		t.Fatalf("MCP tool results = %q, want the image placeholder", results)
	}
	want := base64.StdEncoding.EncodeToString(raw)
	if strings.Contains(imageResult, want) {
		t.Fatal("the tool result text carries the base64 image payload")
	}
	body := fm.bodyAt(2)
	msgs, _ := body["messages"].([]any)
	found := false
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "user" {
			continue
		}
		parts, _ := msg["content"].([]any)
		for _, p := range parts {
			pm, _ := p.(map[string]any)
			if pm["type"] != "image_url" {
				continue
			}
			iu, _ := pm["image_url"].(map[string]any)
			u, _ := iu["url"].(string)
			if strings.HasPrefix(u, "data:image/png;base64,") && strings.HasSuffix(u, want) {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("the request is missing the MCP image as an image_url part: %v", body["messages"])
	}
}
