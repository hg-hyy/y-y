package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRestoredChatsShowInSidebar reopens the app on a profile with a chat
// outside any project: the chat is in CHATS at once, so the sidebar does not
// look as if the history were lost.
func TestRestoredChatsShowInSidebar(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi", usage: &modelUsage{prompt: 1200, completion: 80}})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	sid := a.cur.sid
	tt.Close()

	b := newTestApp(t, cfg)
	if got := b.convs.Peek(); len(got) != 1 || got[0].sid != sid {
		t.Fatalf("restored %d chats, want the one just used", len(got))
	}
	chats := b.chats.Peek()
	if len(chats) != 1 || chats[0].sid != sid {
		t.Fatalf("CHATS holds %d chats after a restart, want 1", len(chats))
	}
	tt2 := ui.NewTester(b.view, 1120, 760)
	defer tt2.Close()
	tt2.Frame()
	if tt2.HasText("No chats outside a project yet") {
		t.Fatalf("CHATS looks empty after a restart: %q", tt2.Texts())
	}
	if row, ok := tt2.Find("Open chat"); !ok || row.X >= 252 {
		t.Fatalf("the restored chat has no row in the sidebar: %q", tt2.Texts())
	}
	if !tt2.HasText("hello") {
		t.Fatalf("the restored chat is not listed: %q", tt2.Texts())
	}
}

// TestChatsOrderByLastActive puts the chat used most recently at the top of
// CHATS, even when another chat was started later.
func TestChatsOrderByLastActive(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{text: "a1"},
		modelTurn{text: "b1"},
		modelTurn{text: "a2"},
	)
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	first := a.cur
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 2)
	second := a.cur
	// Four newer chats start after the older chat; using the older one
	// again has to bring it back to the top by its last activity, not its
	// start.
	for i := 0; i < 4; i++ {
		extra := a.newConversation()
		extra.title.Set("Extra " + itoa(i))
	}
	// Go back to the older chat and use it again: it is now the latest.
	a.openConversation(first)
	tt.Frame()
	sendPrompt(t, tt, "follow up")
	waitTurnDone(t, tt, a, 4)
	live := a.chats.Peek()
	if len(live) != 6 || live[0] != first {
		t.Fatalf("CHATS puts %q first, want the chat used last %q",
			live[0].title.Peek(), first.title.Peek())
	}
	if got := live[len(live)-1]; got != second {
		t.Fatalf("CHATS leaves %q at the bottom, want the stale chat %q",
			got.title.Peek(), second.title.Peek())
	}
	tt.Close()

	b := newTestApp(t, cfg)
	chats := b.chats.Peek()
	if len(chats) != 2 || chats[0].sid != first.sid || chats[1].sid != second.sid {
		t.Fatalf("CHATS after a restart holds %d chats, first %q",
			len(chats), chats[0].title.Peek())
	}
}

// TestRestoredChatTakesNameOnFirstSend gives a restored chat whose meta still
// says "New chat" its name on the next message, and keeps that name across
// another restart.
func TestRestoredChatTakesNameOnFirstSend(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "one"}, modelTurn{text: "two"})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "old question")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	sid := a.cur.sid
	tt.Close()

	// Older profiles kept the placeholder name in meta.json.
	m := readMeta(t, a.cur.store)
	m.Title = "New chat"
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sessionDirOf(t, sid), "meta.json"), string(raw)+"\n")

	b := newTestApp(t, cfg)
	var restored *conversation
	for _, c := range b.convs.Peek() {
		if c.sid == sid {
			restored = c
		}
	}
	if restored == nil {
		t.Fatal("the chat did not come back after a restart")
	}
	if got := restored.title.Peek(); got != "New chat" {
		t.Fatalf("restored title = %q, want the placeholder", got)
	}
	tt2 := ui.NewTester(b.view, 1120, 760)
	tt2.Frame()
	sendPrompt(t, tt2, "name it now")
	waitTurnDone(t, tt2, b, 4)
	tt2.Frame()
	if got := readMeta(t, b.cur.store).Title; got != "name it now" {
		t.Fatalf("meta.json title = %q after the first send", got)
	}
	tt2.Close()

	c := newTestApp(t, cfg)
	for _, conv := range c.convs.Peek() {
		if conv.sid == sid {
			if got := conv.title.Peek(); got != "name it now" {
				t.Fatalf("title after the second restart = %q", got)
			}
			return
		}
	}
	t.Fatal("the chat is gone after the second restart")
}

// TestChatSwitchReusesUnchangedStore checks that switching back to an idle
// chat nobody else changed reuses the loaded store and its turns instead of
// reopening the transcript folder on every switch, while a transcript another
// process changed is read again.
func TestChatSwitchReusesUnchangedStore(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "first answer"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	first := a.cur
	store := first.store
	if store == nil {
		t.Fatal("the chat has no transcript store after its turn")
	}
	turns := a.turns.Peek()

	a.newChat()
	tt.Frame()
	a.openConversation(first)
	tt.Frame()
	if first.store != store {
		t.Fatal("switching back to an unchanged chat reopened its transcript")
	}
	if got := a.turns.Peek(); len(got) != len(turns) || len(got) == 0 || got[0] != turns[0] {
		t.Fatalf("switching back rebuilt the turns of an unchanged chat: %d -> %d turns", len(turns), len(got))
	}

	// Another process writes the transcript while the chat is left behind.
	a.newChat()
	tt.Frame()
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openConversation(first)
	tt.Frame()
	if first.store == store {
		t.Fatal("switching back kept a store whose transcript changed on disk")
	}
}
