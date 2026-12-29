package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
	"yy/internal/remoteclient"
	"yy/internal/transcript"
)

// TestSessionsPollFindsDesktopChat checks the chat list on the phone picks
// up a chat started on the desktop while the list stays on screen, without a
// pull or a tap on 刷新.
func TestSessionsPollFindsDesktopChat(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(k, home)
	}
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	ws := t.TempDir()
	srv, err := remote.New(remote.Options{
		Listen:      "127.0.0.1:0",
		Workspace:   ws,
		DevicesPath: filepath.Join(t.TempDir(), "devices.json"),
		Host:        testHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	code, _, _ := srv.PairingInfo()
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })
	waitFor(t, "first list load", func() bool { return !a.refreshing.Peek() })
	if len(a.sessions.Peek()) != 0 {
		t.Fatalf("sessions before the desktop chat = %+v", a.sessions.Peek())
	}

	// The desktop starts a chat in the workspace: the next quiet poll lists it.
	dir, err := transcript.SessionDir("desk-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "Started on desktop", Cwd: ws, Turn: 1}); err != nil {
		t.Fatal(err)
	}
	a.pollSessionsOnce()
	waitFor(t, "polled chat", func() bool {
		for _, s := range a.sessions.Peek() {
			if s.ID == "desk-1" && s.Title == "Started on desktop" {
				return true
			}
		}
		return false
	})
	if a.status.Peek() != "" {
		t.Fatalf("a quiet poll left a status: %q", a.status.Peek())
	}
}

// TestTranscriptHidesCompactionSummary checks the phone's chat lines never
// carry the compaction summary or its archive pointer: the transcript
// parsing drops them, so the chat shows only what was said.
func TestTranscriptHidesCompactionSummary(t *testing.T) {
	raw := "user: 开始\n" +
		"assistant: [Summary]\n## Goal\nsecret plan\n\n<compaction_archives>\nOlder messages removed from this chat are archived at:\n- /tmp/archive.md\n</compaction_archives>\n" +
		"assistant: 完成\n"
	lines := linesFromMessages(remoteclient.ParseMessages(raw))
	if len(lines) != 2 || lines[0].kind != "user" || lines[0].text != "开始" || lines[1].kind != "yy" || lines[1].text != "完成" {
		t.Fatalf("lines = %+v, want only the typed message and the reply", lines)
	}
}

// TestPhoneShowsHandoverMentionOnly checks the phone's read path for a chat
// started with @handover.md on the desktop: the stored prompt carries the
// expanded handover.md blocks and yy's ask-first note, but the phone shows
// only the mention the person typed, never the document body as their
// message.
func TestPhoneShowsHandoverMentionOnly(t *testing.T) {
	raw := "user: @handover.md\n\nFile `handover.md`:\n```md\n# Handover\nsecret handover body\n```\n\n[yy] The person sent only the handover document, with no instruction yet.\n" +
		"assistant: 这份 handover 文档概述了项目状态。\n\n请问你希望接下来做哪一步？\n"
	lines := linesFromMessages(remoteclient.ParseMessages(raw))
	if len(lines) != 2 || lines[0].kind != "user" || lines[0].text != "@handover.md" || lines[1].kind != "yy" {
		t.Fatalf("lines = %+v, want the typed mention and the reply", lines)
	}
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	a.screen.Set("chat")
	a.sessionTitle.Set("handover chat")
	a.lines.Set(lines)
	tt.Frame()
	if !tt.HasText("@handover.md") {
		t.Fatalf("first user message missing: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		for _, bad := range []string{"File `handover.md`", "# Handover", "secret handover body", "[yy]"} {
			if strings.Contains(text, bad) {
				t.Fatalf("phone printed the expanded handover document (%q): %q", bad, text)
			}
		}
	}
}

// TestMergeTranscriptLinesKeepsArtifacts checks a transcript reload keeps
// the tool steps and artifact cards already on screen instead of wiping
// them with the text-only transcript.
func TestMergeTranscriptLinesKeepsArtifacts(t *testing.T) {
	old := []chatLine{
		{kind: "user", text: "写文件"},
		{kind: "tool", text: "✓ 写文件", callID: "c1", done: true},
		{kind: "yy", text: "正在写"},
		{kind: "artifact", text: "a.md", path: "a.md", name: "a.md", action: "Created"},
		{kind: "yy", text: "完成"},
	}
	fresh := []chatLine{
		{kind: "user", text: "写文件"},
		{kind: "yy", text: "完成"},
	}
	got := mergeTranscriptLines(old, fresh)
	if len(got) != 4 {
		t.Fatalf("merged lines = %+v, want the fresh text plus the tool and artifact", got)
	}
	if got[0].kind != "user" || got[1].kind != "tool" || got[1].callID != "c1" || got[2].kind != "yy" || got[2].text != "完成" || got[3].kind != "artifact" || got[3].path != "a.md" {
		t.Fatalf("merged lines = %+v", got)
	}
	// Without any kept line the fresh transcript replaces the old one.
	plain := mergeTranscriptLines([]chatLine{{kind: "yy", text: "旧"}}, fresh)
	if len(plain) != 2 || plain[0].text != "写文件" || plain[1].text != "完成" {
		t.Fatalf("plain reload = %+v", plain)
	}
}
