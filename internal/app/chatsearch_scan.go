// Chat search scan: walks every chat's transcript (and archive, and saved
// pruned outputs with --tools) on a background goroutine, matching every
// term against titles, message texts and tool data.
package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/transcript"
)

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
// every term must appear. Side chats are left out unless opt.all is set, and
// tool calls and results unless opt.tools. A transcript that cannot be read
// is counted in skipped and does not stop the scan; nothing is written to
// disk.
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
	record := func(h searchHit) {
		if len(res.hits) < searchMaxHits {
			h.key = len(res.hits)
			res.hits = append(res.hits, h)
		}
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
		if _, ok := textMatches(title, terms); ok {
			res.total++
			record(searchHit{sid: info.ID, convID: convID, title: title, snippet: title,
				spans: allTermSpans(title, terms), titleHit: true})
		}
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
				for _, txt := range messageTexts(m, opt) {
					addText(searchHit{sid: info.ID, convID: convID, title: title, turn: turns[i], reply: reply}, txt)
				}
			}
		}
		if arch, aerr := transcript.ReadArchive(info.Dir); aerr == nil {
			for i, e := range arch {
				if i%32 == 0 {
					if err := ctx.Err(); err != nil {
						return res, err
					}
				}
				archReply := e.Message != nil && e.Message.Role != message.RoleUser
				for _, txt := range messageTexts(e.Message, opt) {
					addText(searchHit{sid: info.ID, convID: convID, title: title, turn: e.Turn, reply: archReply, archived: true}, txt)
				}
			}
		}
		if opt.tools {
			a.scanOutputs(ctx, info, convID, title, terms, &res, record, addText)
		}
	}
	return res, nil
}

// messageTexts lists the searchable texts of one message: the user's shown
// prompt and the assistant's text, and with opt.tools the tool calls'
// arguments and the tool results.
func messageTexts(m *message.Message, opt searchOptions) []string {
	if m == nil {
		return nil
	}
	var out []string
	switch m.Role {
	case message.RoleUser:
		if text := shownPrompt(m); text != "" {
			out = append(out, text)
		}
	case message.RoleAssistant:
		for _, ct := range m.Contents {
			switch v := ct.(type) {
			case *message.TextContent:
				if v != nil && v.Text != "" {
					out = append(out, v.Text)
				}
			case *message.FunctionCallContent:
				if opt.tools && v != nil && v.Arguments != "" {
					out = append(out, v.Arguments)
				}
			}
		}
	case message.RoleTool:
		if !opt.tools {
			return nil
		}
		for _, ct := range m.Contents {
			if fr, ok := ct.(*message.FunctionResultContent); ok && fr != nil {
				if txt := resultText(fr.Result); txt != "" {
					out = append(out, txt)
				}
			}
		}
	}
	return out
}

// scanOutputs searches the saved pruned tool outputs (outputs/pruned-*.txt)
// of a chat when --tools is given. They are hits of their own, not tied to a
// turn in the window. journal.jsonl and last_good.json are left out: the
// journal repeats tool results already in the transcript and last_good is a
// copy of transcript.json.
func (a *app) scanOutputs(ctx context.Context, info session.Info, convID int, title string, terms []string, res *searchResult, record func(searchHit), addText func(searchHit, string)) {
	files, _ := filepath.Glob(filepath.Join(info.Dir, "outputs", "pruned-*.txt"))
	sort.Strings(files)
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		st, err := os.Stat(f)
		if err != nil || st.IsDir() || st.Size() > 8<<20 {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		addText(searchHit{sid: info.ID, convID: convID, title: title, output: true}, string(raw))
	}
}
