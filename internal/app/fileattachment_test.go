package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFileAttachmentPillIsSentInPrompt checks a file attached to the chat
// shows as a pill, can be sent without any typed text, reaches the model as
// a fenced block in the prompt, and stays in the sent message as a pill that
// opens the file.
func TestFileAttachmentPillIsSentInPrompt(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "got it"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("# notes\nsecret-token-42\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !a.addFileAttachment(path) {
		t.Fatalf("addFileAttachment(%q) failed", path)
	}
	if a.addFileAttachment(path) {
		// A second add is a no-op rather than a duplicate pill.
	}
	tt.Frame()
	if len(a.atts.Peek()) != 1 {
		t.Fatalf("attachments = %d, want 1", len(a.atts.Peek()))
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("adding a file wrote into the draft: %q", got)
	}

	// The pill alone can be sent, with no text in the field.
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
	if len(a.atts.Peek()) != 0 {
		t.Fatal("attachments were not cleared after sending")
	}
	body := fm.bodyAt(0)
	msgs, _ := body["messages"].([]any)
	var userText string
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "user" {
			continue
		}
		switch c := msg["content"].(type) {
		case string:
			userText += c
		case []any:
			for _, p := range c {
				pm, _ := p.(map[string]any)
				if text, _ := pm["text"].(string); text != "" {
					userText += text
				}
			}
		}
	}
	if !strings.Contains(userText, "secret-token-42") || !strings.Contains(userText, "File `") {
		t.Fatalf("the prompt lacks the attached file's contents: %q", userText)
	}

	// The sent message keeps the file as a pill; clicking it opens the file.
	var pill ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && ai.Name == "notes.md" {
			pill = ai.Bounds
		}
	}
	if pill.W == 0 {
		t.Fatalf("the sent pill is not shown: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2})
	tt.Frame()
	if !a.panel.Peek() || a.panelTab.Peek() != tabDoc || filepath.Clean(a.docPath.Peek()) != filepath.Clean(path) {
		t.Fatalf("panel=%v tab=%v doc=%q, want %q open", a.panel.Peek(), a.panelTab.Peek(), a.docPath.Peek(), path)
	}
}
