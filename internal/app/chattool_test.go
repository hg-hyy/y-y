package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/tool"
)

// callSearchChats runs the search_chats tool with raw JSON arguments.
func callSearchChats(t *testing.T, a *app, args string) string {
	t.Helper()
	ft, ok := a.searchChatsTool().(tool.FuncTool)
	if !ok {
		t.Fatal("search_chats is not a FuncTool")
	}
	out, err := ft.Call(context.Background(), args)
	if err != nil {
		t.Fatalf("search_chats(%s): %v", args, err)
	}
	s, _ := out.(string)
	return s
}

// TestSearchChatsTool checks the read-only search_chats tool: it is mounted
// in normal and plan mode, returns chat id, turn and a short snippet, honours
// the side and tool switches and the hit limit, and never dumps a whole text.
func TestSearchChatsTool(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	now := time.Now()
	long := "zebra start " + strings.Repeat("filler ", 60) + "tail-marker-xyz"
	writeSearchSession(t, "s-t1", "Zebra chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":`+strconv.Quote(long)+`}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the zebra answer"}]}`)
	writeSearchSession(t, "s-side", "Side chat", true, now.Add(-time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"zebra side"}]}`)
	dir := sessionDirOf(t, "s-t1")
	writeTestFile(t, dir+"/outputs/pruned-c1.txt", "zebra saved output\n")

	// Mounted in normal mode and in plan mode, and named in the tool list.
	has := func(list []tool.Tool) bool {
		for _, tl := range list {
			if tl.Name() == "search_chats" {
				return true
			}
		}
		return false
	}
	if !has(a.tools()) {
		t.Fatal("tools() does not mount search_chats")
	}
	if !has(a.planTools()) {
		t.Fatal("planTools() does not mount search_chats")
	}
	if names := strings.Join(a.toolNames(), ","); !strings.Contains(names, "search_chats") {
		t.Fatalf("toolNames() lacks search_chats: %s", names)
	}
	if a.readOnlyOn() {
		t.Fatal("the test app should not start read-only")
	}
	a.planMode.Set(true)
	if names := strings.Join(a.toolNames(), ","); !strings.Contains(names, "search_chats") {
		t.Fatalf("read-only toolNames() lacks search_chats: %s", names)
	}
	a.planMode.Set(false)

	out := callSearchChats(t, a, `{"query":"zebra"}`)
	for _, want := range []string{"chat s-t1", "turn 1", "the zebra answer", "zebra start"} {
		if !strings.Contains(out, want) {
			t.Fatalf("search_chats = %q, want %q", out, want)
		}
	}
	if strings.Contains(out, "s-side") {
		t.Fatalf("default search included the side chat: %q", out)
	}
	if strings.Contains(out, "saved output") {
		t.Fatalf("default search included saved outputs: %q", out)
	}
	if strings.Contains(out, "tail-marker-xyz") {
		t.Fatalf("search_chats returned the whole text instead of a snippet: %q", out)
	}
	if !strings.Contains(out, "…") {
		t.Fatalf("the long snippet was not cut with an ellipsis: %q", out)
	}

	if out := callSearchChats(t, a, `{"query":"zebra","include_side":true}`); !strings.Contains(out, "s-side") {
		t.Fatalf("include_side did not search the side chat: %q", out)
	}
	if out := callSearchChats(t, a, `{"query":"zebra","include_tools":true}`); strings.Contains(out, "saved output") || strings.Contains(out, "pruned-c1") {
		t.Fatalf("include_tools searched tool data or saved outputs: %q", out)
	}
	if out := callSearchChats(t, a, `{"query":"zebra","limit":1}`); !strings.Contains(out, "showing the first 1") {
		t.Fatalf("limit 1 did not cap the list: %q", out)
	}
	if out := callSearchChats(t, a, `{"query":"no-such-words-anywhere"}`); !strings.Contains(out, "No chat matches") {
		t.Fatalf("no-match reply = %q", out)
	}
	ft := a.searchChatsTool().(tool.FuncTool)
	res, err := ft.Call(context.Background(), `{"query":"  "}`)
	if err == nil || !strings.Contains(err.Error(), "query is required") {
		t.Fatalf("empty query = %v, %v, want a query is required error", res, err)
	}
}
