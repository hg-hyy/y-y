package app

import (
	"context"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// maxMemorySourceBytes caps the material a memory write is checked against,
// so a very long chat costs nothing per write.
const maxMemorySourceBytes = 192 << 10

// conversationSourceText is the material a memory write is checked against:
// what the person typed in this chat and what its tools returned, but not
// the model's own replies (a literal the model made up must not prove
// itself). The newest messages come first, up to maxMemorySourceBytes.
func conversationSourceText(store *transcript.Store) string {
	if store == nil {
		return ""
	}
	items := store.ItemsCopy()
	var b strings.Builder
	for i := len(items) - 1; i >= 0 && b.Len() < maxMemorySourceBytes; i-- {
		m := items[i]
		if m == nil {
			continue
		}
		switch m.Role {
		case message.RoleUser:
			if text := transcript.ShownPrompt(m); text != "" {
				b.WriteString(text)
				b.WriteString("\n")
			}
		case message.RoleTool:
			for _, ct := range m.Contents {
				if fr, ok := ct.(*message.FunctionResultContent); ok && fr != nil {
					if txt := resultText(fr.Result); txt != "" {
						b.WriteString(txt)
						b.WriteString("\n")
					}
				}
			}
		}
	}
	return b.String()
}

// memorySourceFor is the source text of a memory write running in ctx: this
// turn's prompt plus the chat's transcript of user text and tool results.
// "" when the run has no transcript (headless runs), which skips the
// provenance check.
func (a *app) memorySourceFor(ctx context.Context) string {
	rc := runFrom(ctx)
	if rc == nil {
		return ""
	}
	var b strings.Builder
	if text := strings.TrimSpace(transcript.StripContextBlock(rc.prompt)); text != "" {
		b.WriteString(text)
		b.WriteString("\n")
	}
	if c := a.conversationByID(rc.conv); c != nil && c.store != nil {
		b.WriteString(conversationSourceText(c.store))
	}
	return b.String()
}
