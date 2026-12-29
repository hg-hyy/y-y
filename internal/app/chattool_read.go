// search_chats turn reading: given a chat id and a turn range, return the
// full turns from transcript.json and the compaction archive, capped like
// read_file and saved whole under the chat's outputs folder when longer.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
	"yy/internal/tools"
	"yy/internal/transcript"
)

const (
	// chatReadDefaultTurns is how many turns a read covers when to_turn is
	// left out: from_turn and the next two.
	chatReadDefaultTurns = 3
	// chatReadMaxTurns is the most turns one read returns.
	chatReadMaxTurns = 10
)

// readChatTurns reads turns from a chat for search_chats' chat_id mode: chat
// id and turn range in, the full turns out. Only a chat folder under the
// sessions root is read (the id must be one safe path element), the chat
// must exist and not be a side chat unless include_side is set, and the
// range is clamped to the turns the chat has.
func (a *app) readChatTurns(ctx context.Context, in tools.ChatSearchInput) (string, error) {
	id := strings.TrimSpace(in.ChatID)
	if !transcript.ValidSessionID(id) {
		return "", fmt.Errorf("invalid chat id %q", id)
	}
	dir, err := transcript.SessionDir(id)
	if err != nil {
		return "", err
	}
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return "", fmt.Errorf("no chat with id %q", id)
	}
	meta, merr := transcript.ReadMeta(dir)
	if merr != nil {
		return "", fmt.Errorf("no chat with id %q", id)
	}
	if meta.Side && !in.IncludeSide {
		return "", fmt.Errorf("chat %q is a side chat: set include_side to read it", id)
	}
	from, to := in.FromTurn, in.ToTurn
	if from < 0 || to < 0 {
		return "", fmt.Errorf("from_turn and to_turn must not be negative")
	}
	if from == 0 {
		from = 1
	}
	if to == 0 {
		to = from + chatReadDefaultTurns - 1
	}
	if to < from {
		return "", fmt.Errorf("to_turn %d is before from_turn %d", to, from)
	}
	if to-from >= chatReadMaxTurns {
		to = from + chatReadMaxTurns - 1
	}
	entries, maxTurn, err := transcript.ReadTurnRange(dir, from, to)
	if err != nil {
		return toolText("", err)
	}
	title := chatReadTitle(meta)
	if maxTurn == 0 {
		return fmt.Sprintf("Chat %s (%s) has no turns yet.", id, title), nil
	}
	if from > maxTurn {
		return fmt.Sprintf("Chat %s (%s) has turns 1-%d; nothing to read for turns %d-%d.", id, title, maxTurn, from, to), nil
	}
	if to > maxTurn {
		to = maxTurn
	}
	body := chatTurnText(entries, from, to, in)
	if strings.TrimSpace(body) == "" {
		return fmt.Sprintf("Chat %s (%s) has no messages in turns %d-%d.", id, title, from, to), nil
	}
	full := fmt.Sprintf("Chat %s (%s), turns %d-%d of %d:\n%s", id, title, from, to, maxTurn, body)
	if len([]rune(full)) <= tools.ReadLimitRunes {
		return full, nil
	}
	out := tools.TruncateTail(full, tools.ReadLimitRunes)
	if path, note := saveChatReadOutput(ctx, full); path != "" {
		out += fmt.Sprintf("\n[full turns saved to %s]%s", path, note)
	}
	return out, nil
}

// chatReadTitle is the chat's title for a read's header line.
func chatReadTitle(meta transcript.Meta) string {
	if t := strings.TrimSpace(meta.Title); t != "" {
		return t
	}
	return "New chat"
}

// chatTurnText renders the entries of turns from..to as blocks: a header per
// turn naming where its messages came from (transcript or archived), then
// the user prompt and assistant text of each message. The <context> block
// at the start of a user message is dropped unless include_context is set,
// and tool calls and results are summarized only with include_tools. The
// text is returned as it was stored, without adding another external-content
// wrapper around it.
func chatTurnText(entries []transcript.TurnEntry, from, to int, in tools.ChatSearchInput) string {
	var b strings.Builder
	for turn := from; turn <= to; turn++ {
		var lines []string
		live, archived := false, false
		for _, e := range entries {
			if e.Turn != turn {
				continue
			}
			if e.Archived {
				archived = true
			} else {
				live = true
			}
			lines = append(lines, chatTurnMessage(e.Message, in)...)
		}
		if !live && !archived {
			continue
		}
		source := "transcript"
		switch {
		case archived && !live:
			source = "archived"
		case archived && live:
			source = "transcript + archived"
		}
		fmt.Fprintf(&b, "--- turn %d (%s) ---\n", turn, source)
		if len(lines) == 0 {
			b.WriteString("(no text)\n")
			continue
		}
		for _, line := range lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// chatTurnMessage lists the lines one message shows in a turn read: the
// user's prompt (or the whole text with include_context), the assistant's
// text, and with include_tools one-line tool call and result summaries.
func chatTurnMessage(m *message.Message, in tools.ChatSearchInput) []string {
	if m == nil {
		return nil
	}
	var out []string
	switch m.Role {
	case message.RoleUser:
		text := strings.TrimSpace(m.Contents.Text())
		if text == "" || strings.HasPrefix(text, "[harness] ") {
			return nil
		}
		if !in.IncludeContext {
			text = transcript.StripContextBlock(text)
		}
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, "user: "+text)
		}
	case message.RoleAssistant:
		for _, ct := range m.Contents {
			switch v := ct.(type) {
			case *message.TextContent:
				if v != nil {
					if t := shown.AssistantText(v.Text); t != "" {
						out = append(out, "assistant: "+t)
					}
				}
			case *message.FunctionCallContent:
				if in.IncludeTools && v != nil {
					out = append(out, fmt.Sprintf("tool call: %s %s", v.Name, chatToolSnippet(v.Arguments)))
				}
			}
		}
	case message.RoleTool:
		if !in.IncludeTools {
			return nil
		}
		for _, ct := range m.Contents {
			if fr, ok := ct.(*message.FunctionResultContent); ok && fr != nil {
				if txt := resultText(fr.Result); strings.TrimSpace(txt) != "" {
					out = append(out, "tool result: "+chatToolSnippet(txt))
				}
			}
		}
	}
	return out
}

// saveChatReadOutput writes the complete turn range under the current chat's
// outputs folder as search-chats-<unixnano>.txt and returns its path and a
// note for the tool result, or "" when the run has no chat folder to write to.
func saveChatReadOutput(ctx context.Context, content string) (string, string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return "", ""
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil {
		return "", ""
	}
	name := fmt.Sprintf("search-chats-%d.txt", time.Now().UnixNano())
	return writeOutputFile(filepath.Join(dir, "outputs"), name, content)
}
