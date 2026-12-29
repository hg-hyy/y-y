// Chat search scan: walks every chat's transcript and archive on a
// background goroutine, matching every term against chat titles, user
// messages, replies and artifact names — only what the person saw. Tool
// calls, tool results, thinking and saved pruned outputs are never read.
package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/shown"
	"yy/internal/transcript"
)

// searchOptions are the flags and limits of one scan. The zero value is
// /search's own: side chats left out, every chat in scope, desktop limits.
type searchOptions struct {
	all bool
	// scope limits the scan to the chats it accepts; nil scans every chat.
	scope func(id string, meta transcript.Meta) bool
	// skipTitle leaves title matches out of the result (the remote tool
	// filters titles on the client instead).
	skipTitle bool
	// maxHits caps the hits kept; 0 keeps searchMaxHits.
	maxHits int
	// maxPerConv caps the hits kept per chat; 0 has no per-chat cap.
	maxPerConv int
}

// searchResult is what one scan produced: the hits kept, the total number of
// matches found, how many chats could not be read and whether the hit limit
// dropped matches.
type searchResult struct {
	hits      []searchHit
	total     int
	skipped   int
	truncated bool
}

// searchConv is a conversation snapshot taken on the UI thread: the id and
// title of an open chat, so a background scan never reads app state.
type searchConv struct {
	id    int
	title string
}

// searchSnapshot is the read-only view a scan works from.
type searchSnapshot struct {
	root  string
	convs map[string]searchConv
}

// searchSnapshot takes the chat list and session folder on the UI thread.
func (a *app) searchSnapshot() searchSnapshot {
	snap := searchSnapshot{root: a.sessionRoot(), convs: map[string]searchConv{}}
	for _, c := range a.convs.Peek() {
		if c != nil && c.sid != "" {
			snap.convs[c.sid] = searchConv{id: c.id, title: strings.TrimSpace(c.title.Peek())}
		}
	}
	return snap
}

// searchChats scans every chat's transcript.json under the sessions folder
// for query, ignoring case; a Chinese query matches as a plain substring and
// every term must appear. Side chats are left out unless opt.all is set. A
// transcript that cannot be read is counted in skipped and does not stop the
// scan; nothing is written to disk.
func (a *app) searchChats(query string, opt searchOptions) (hits []searchHit, skipped int, err error) {
	res, err := a.runSearch(context.Background(), query, opt, a.searchSnapshot())
	return res.hits, res.skipped, err
}

// runSearch is the scan itself. It reads only files and its snapshot, so it
// is safe to run on a background goroutine; ctx cancels it between chats
// and messages.
func (a *app) runSearch(ctx context.Context, query string, opt searchOptions, snap searchSnapshot) (searchResult, error) {
	terms := searchTerms(query)
	var res searchResult
	if len(terms) == 0 {
		return res, nil
	}
	infos, err := session.List(snap.root)
	if err != nil {
		return res, err
	}
	maxHits := opt.maxHits
	if maxHits <= 0 {
		maxHits = searchMaxHits
	}
	perConv := map[string]int{}
	record := func(h searchHit) {
		if len(res.hits) >= maxHits {
			res.truncated = true
			return
		}
		if opt.maxPerConv > 0 && perConv[h.sid] >= opt.maxPerConv {
			res.truncated = true
			return
		}
		perConv[h.sid]++
		h.key = len(res.hits)
		res.hits = append(res.hits, h)
	}
	addText := func(base searchHit, text string) {
		snippets, total := searchTextHits(text, terms)
		if total == 0 {
			return
		}
		res.total += total
		for _, sh := range snippets {
			h := base
			h.terms = terms
			h.snippet = sh.text
			h.spans = sh.spans
			record(h)
		}
	}
	for _, info := range infos {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if info.Meta.Side && !opt.all {
			continue
		}
		if opt.scope != nil && !opt.scope(info.ID, info.Meta) {
			continue
		}
		title := info.Meta.Title
		convID := 0
		if c, ok := snap.convs[info.ID]; ok {
			convID = c.id
			if c.title != "" {
				title = c.title
			}
		}
		if strings.TrimSpace(title) == "" {
			title = "New chat"
		}
		if !opt.skipTitle {
			if _, ok := textMatches(title, terms); ok {
				res.total++
				record(searchHit{sid: info.ID, convID: convID, title: title, snippet: title,
					spans: allTermSpans(title, terms), titleHit: true})
			}
		}
		base := searchHit{sid: info.ID, convID: convID, title: title}
		items, rerr := transcript.ReadItems(info.Dir)
		if rerr != nil {
			if !errors.Is(rerr, fs.ErrNotExist) {
				res.skipped++
			}
		} else {
			turns := turnNumbers(items, info.Meta.Turn)
			for i, m := range items {
				if i%32 == 0 {
					if err := ctx.Err(); err != nil {
						return res, err
					}
				}
				reply := m != nil && m.Role != message.RoleUser
				for _, txt := range messageTexts(m) {
					h := base
					h.turn = turns[i]
					h.reply = reply
					addText(h, txt)
				}
			}
			scanArtifactNames(items, turns, base, addText)
		}
		if arch, aerr := transcript.ReadArchive(info.Dir); aerr == nil {
			archMsgs := make([]*message.Message, 0, len(arch))
			archTurns := make([]int, 0, len(arch))
			for i, e := range arch {
				if i%32 == 0 {
					if err := ctx.Err(); err != nil {
						return res, err
					}
				}
				archReply := e.Message != nil && e.Message.Role != message.RoleUser
				for _, txt := range messageTexts(e.Message) {
					h := base
					h.turn = e.Turn
					h.reply = archReply
					h.archived = true
					addText(h, txt)
				}
				archMsgs = append(archMsgs, e.Message)
				archTurns = append(archTurns, e.Turn)
			}
			archBase := base
			archBase.archived = true
			scanArtifactNames(archMsgs, archTurns, archBase, addText)
		}
	}
	return res, nil
}

// messageTexts lists the searchable texts of one message: the user's shown
// prompt without the file blocks @mentions and attachments expand into, and
// the assistant's text (without compaction summaries or archive pointers).
// Tool calls, results, thinking and harness notes are never searched.
func messageTexts(m *message.Message) []string {
	if m == nil {
		return nil
	}
	var out []string
	switch m.Role {
	case message.RoleUser:
		// Match what the person typed, not the file blocks an @mention or
		// attachment expanded into the prompt for the model.
		if text := transcript.UserText(m); text != "" {
			out = append(out, text)
		}
	case message.RoleAssistant:
		for _, ct := range m.Contents {
			if v, ok := ct.(*message.TextContent); ok && v != nil && v.Text != "" {
				if t := shown.AssistantText(v.Text); t != "" {
					out = append(out, t)
				}
			}
		}
	}
	return out
}

// artifactNameFromCall is the name a successful write_file or edit_file call
// produced, or "" for a call that failed or names no file.
func artifactNameFromCall(tool, args, result string) string {
	if _, ok := artifactCallAction(tool, strings.TrimSpace(result)); !ok {
		return ""
	}
	path, ok := jsonStringField(args, "path")
	if !ok {
		return ""
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}

// scanArtifactNames adds a hit for the name of every file a reply wrote or
// edited, so searching for a file name finds the turn that made it. Only
// calls whose tool result says they succeeded count, and turns[i] must give
// the turn number of msgs[i].
func scanArtifactNames(msgs []*message.Message, turns []int, base searchHit, addText func(searchHit, string)) {
	pending := map[string]artifactCall{}
	for i, m := range msgs {
		if m == nil || i >= len(turns) {
			continue
		}
		switch m.Role {
		case message.RoleUser:
			pending = map[string]artifactCall{}
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				if v, ok := ct.(*message.FunctionCallContent); ok && v != nil && isArtifactTool(v.Name) {
					pending[v.CallID] = artifactCall{tool: v.Name, args: v.Arguments}
				}
			}
		case message.RoleTool:
			for _, ct := range m.Contents {
				fr, ok := ct.(*message.FunctionResultContent)
				if !ok || fr == nil {
					continue
				}
				call, ok := pending[fr.CallID]
				if !ok {
					continue
				}
				delete(pending, fr.CallID)
				name := artifactNameFromCall(call.tool, call.args, resultText(fr.Result))
				if name == "" {
					continue
				}
				h := base
				h.turn = turns[i]
				h.reply = true
				h.artifact = true
				addText(h, name)
			}
		}
	}
}
