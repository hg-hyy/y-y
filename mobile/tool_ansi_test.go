package main

import (
	"strings"
	"testing"

	"yy/internal/remoteclient"
)

// Tool output from colored terminals (PowerShell's Format-Table, git,
// pytest) carries ANSI escape sequences. The phone has no terminal to
// interpret them, so they must not reach the chat: they showed as boxes.
func TestToolOutputDropsTerminalEscapes(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	a.handleEvent(remoteclient.Event{
		Type: remoteclient.EventToolCall, CallID: "c1",
		Lead: "运行", Strong: "powershell", Tail: "\x1b[31mGet-Process\x1b[0m",
	})
	// The desktop clips a long result, which can cut an escape sequence in
	// half; the truncated tail must go too, not stay as stray characters.
	a.handleEvent(remoteclient.Event{
		Type:   remoteclient.EventToolResult,
		CallID: "c1",
		Text:   "\x1b[32;1mName\x1b[0m \x1b[36mId\x1b[0m\n\x1b[31;1mError\x1b[0m \x1b]0;title\x07ok\n\x1b[2J\x1b[?25l...\x1b[3",
	})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolEnd, CallID: "c1"})
	a.handleEvent(remoteclient.Event{
		Type: remoteclient.EventArtifact, Path: "/w/a.txt", Name: "a.txt",
		Action: "Updated", Size: 10, Preview: "\x1b[32m+ new line\x1b[0m",
	})

	ls := a.lines.Peek()
	if len(ls) != 2 {
		t.Fatalf("lines = %+v", ls)
	}
	tool, art := ls[0], ls[1]
	if strings.ContainsRune(tool.text, 0x1b) || strings.Contains(tool.text, "[31") || strings.Contains(tool.text, "0m") {
		t.Fatalf("tool line kept escapes: %q", tool.text)
	}
	if !strings.Contains(tool.text, "powershell") || !strings.Contains(tool.text, "Get-Process") {
		t.Fatalf("tool line lost its words: %q", tool.text)
	}
	if strings.ContainsRune(tool.result, 0x1b) || strings.Contains(tool.result, "[32") || strings.Contains(tool.result, "0m") || strings.Contains(tool.result, "title") {
		t.Fatalf("tool result kept escapes: %q", tool.result)
	}
	for _, want := range []string{"Name", "Id", "Error", "ok"} {
		if !strings.Contains(tool.result, want) {
			t.Fatalf("tool result lost %q: %q", want, tool.result)
		}
	}
	if strings.ContainsRune(art.preview, 0x1b) || strings.Contains(art.preview, "0m") {
		t.Fatalf("artifact preview kept escapes: %q", art.preview)
	}
	if !strings.Contains(art.preview, "+ new line") {
		t.Fatalf("artifact preview = %q", art.preview)
	}
}
