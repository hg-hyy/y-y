package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMain doubles as a fake stdio MCP server: when YY_MCP_HELPER is set the
// test binary runs the server instead of the tests, so a client can start it
// as a subprocess exactly as it starts a real one.
func TestMain(m *testing.M) {
	if os.Getenv("YY_MCP_HELPER") == "1" {
		os.Exit(runFakeStdioServer())
	}
	os.Exit(m.Run())
}

func runFakeStdioServer() int {
	if pidfile := os.Getenv("YY_MCP_PIDFILE"); pidfile != "" {
		if f, err := os.OpenFile(pidfile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
		}
	}
	if os.Getenv("YY_MCP_HELPER_MODE") == "exit" {
		fmt.Fprintln(os.Stderr, "fake server: boom")
		return 1
	}
	srv := newFakeServer()
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// newFakeServer builds the server both the stdio helper and the HTTP tests
// serve.
func newFakeServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	text := func(s string) *mcp.CallToolResult {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
	}
	srv.AddTool(&mcp.Tool{
		Name:        "echo",
		Description: "Echo text back",
		InputSchema: objectSchema(map[string]any{"text": map[string]any{"type": "string"}}),
	}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Text string `json:"text"`
		}
		if len(req.Params.Arguments) > 0 {
			_ = json.Unmarshal(req.Params.Arguments, &in)
		}
		return text("echo: " + in.Text), nil
	})
	srv.AddTool(&mcp.Tool{
		Name:        "env",
		Description: "Return the GREETING variable",
		InputSchema: objectSchema(nil),
	}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return text(os.Getenv("GREETING")), nil
	})
	srv.AddTool(&mcp.Tool{
		Name:        "image",
		Description: "Return a small image",
		InputSchema: objectSchema(nil),
	}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.ImageContent{Data: []byte("hello"), MIMEType: "image/png"},
		}}, nil
	})
	srv.AddTool(&mcp.Tool{
		Name:        "fail",
		Description: "Fail with a tool error",
		InputSchema: objectSchema(nil),
	}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "it broke"}}}, nil
	})
	srv.AddTool(&mcp.Tool{
		Name:        "slow",
		Description: "Answer after five seconds",
		InputSchema: objectSchema(nil),
	}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		select {
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
		}
		return text("late"), nil
	})
	srv.AddTool(&mcp.Tool{
		Name:        "crash",
		Description: "Exit the server mid-call",
		InputSchema: objectSchema(nil),
	}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		fmt.Fprintln(os.Stderr, "crashed mid-call")
		os.Exit(3)
		return nil, nil
	})
	return srv
}

func objectSchema(props map[string]any) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	return map[string]any{"type": "object", "properties": props}
}
