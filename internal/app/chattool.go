// search_chats: the read-only tool that lets the model look in past chats
// without opening the workspace sandbox. It reuses the /search scan, keeps a
// small hit limit and returns only short snippets with the chat id and turn.
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/tools"
)

// chatToolMaxHits is the most hits search_chats returns in one call.
const chatToolMaxHits = 20

// chatToolSnippetLen is how many runes of a match search_chats shows.
const chatToolSnippetLen = 160

// searchChatsTool is the search_chats tool: words in, matching past chats
// with chat id, turn and a short snippet out; a chat id with a turn range
// in, the full turns of that chat out (see chattool_read.go).
func (a *app) searchChatsTool() tool.Tool {
	return functool.MustNew(functool.Config{
		Name:        "search_chats",
		Description: "Search past chats by words (every word must match; quote a phrase) across chat titles, user messages, assistant replies and artifact names (archived turns too); returns chat id, turn and snippet. Give chat_id (from a hit) with from_turn/to_turn to read those turns in full.",
	}, func(ctx context.Context, in tools.ChatSearchInput) (string, error) {
		if strings.TrimSpace(in.ChatID) != "" {
			return a.readChatTurns(ctx, in)
		}
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return "", fmt.Errorf("query is required: give the words to find, or a chat_id with from_turn/to_turn")
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 10
		}
		if limit > chatToolMaxHits {
			limit = chatToolMaxHits
		}
		hits, skipped, err := a.searchChats(query, searchOptions{all: in.IncludeSide})
		if err != nil {
			return toolText("", err)
		}
		if len(hits) == 0 {
			msg := fmt.Sprintf("No chat matches %q.", query)
			if skipped > 0 {
				msg += fmt.Sprintf(" Skipped %d unreadable chat(s).", skipped)
			}
			return msg, nil
		}
		shown := hits
		if len(shown) > limit {
			shown = shown[:limit]
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%d match(es) for %q", len(hits), query)
		if len(hits) > len(shown) {
			fmt.Fprintf(&b, " (showing the first %d)", len(shown))
		}
		b.WriteString(":")
		for _, h := range shown {
			where := fmt.Sprintf("chat %s", h.sid)
			switch {
			case h.titleHit:
				where += ", title"
			default:
				where += fmt.Sprintf(", turn %d", h.turn)
				if h.artifact {
					where += ", artifact"
				}
				if h.archived {
					where += ", archived"
				}
			}
			fmt.Fprintf(&b, "\n- %s (%s): %s", h.title, where, chatToolSnippet(h.snippet))
		}
		if skipped > 0 {
			fmt.Fprintf(&b, "\nSkipped %d unreadable chat(s).", skipped)
		}
		return b.String(), nil
	})
}

// chatToolSnippet cuts a hit's snippet to a short single line for the model.
func chatToolSnippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > chatToolSnippetLen {
		return string(r[:chatToolSnippetLen]) + "…"
	}
	return s
}
