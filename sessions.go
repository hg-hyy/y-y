// Sessions: the chats kept on disk under the sessions folder. This file
// brings them back at startup, rebuilds their turns for the window, writes
// their place and state into meta.json, and runs the chat commands that move
// between sessions or take a turn back.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// sessionRoot is the folder the chats' transcripts live in.
func (a *app) sessionRoot() string {
	if root, err := session.RootDir(); err == nil && root != "" {
		return root
	}
	return filepath.Join(os.TempDir(), "yy", "sessions")
}

// projectByPath finds the project of a folder, ignoring case and trailing
// separators.
func (a *app) projectByPath(path string) *project {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	path = filepath.Clean(path)
	for _, p := range a.projects.Peek() {
		if p.path != "" && strings.EqualFold(filepath.Clean(p.path), path) {
			return p
		}
	}
	return nil
}

// restoreSessions brings the chats kept on disk back into the list: every
// session folder becomes a chat in its project, newest first. A transcript a
// crash left with an unanswered tool call is repaired before it is used.
func (a *app) restoreSessions() {
	root := a.sessionRoot()
	infos, err := session.List(root)
	if err != nil || len(infos) == 0 {
		return
	}
	restored := make([]*conversation, 0, len(infos))
	for _, info := range infos {
		if changed, err := session.Repair(info.Dir); err == nil && changed {
			_ = session.AppendEvent(info.Dir, session.Event{Type: "repair", Text: "an unanswered tool call was repaired"})
		}
		title := info.Meta.Title
		if title == "" {
			title = "New chat"
		}
		began := info.Meta.CreatedAt
		if began.IsZero() {
			began = info.Meta.UpdatedAt
		}
		if began.IsZero() {
			began = time.Now()
		}
		proj := 0
		if p := a.projectByPath(info.Meta.ProjectPath); p != nil {
			proj = p.id
		}
		a.convSeq++
		restored = append(restored, &conversation{
			id:     a.convSeq,
			sid:    info.ID,
			proj:   proj,
			pinned: info.Meta.Pinned,
			title:  ui.NewSignal(title),
			began:  began,
		})
	}
	a.convs.Set(restored)
}

// hasTranscript reports whether the chat has a transcript.json on disk.
func (a *app) hasTranscript(c *conversation) bool {
	if c == nil || c.sid == "" {
		return false
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "transcript.json"))
	return err == nil
}

// hydrate loads a chat's turns from its transcript the first time it is
// opened, so a chat restored at startup shows its history again.
func (a *app) hydrate(c *conversation) {
	if c == nil || c.hydrated {
		return
	}
	c.hydrated = true
	if !a.hasTranscript(c) {
		return
	}
	st := a.ensureStore(c)
	if st == nil {
		return
	}
	c.turns = a.turnsFromStore(c, st)
}

// turnsFromStore rebuilds the window's turns from a transcript: each user
// message opens a turn, and the assistant's text and steps between two user
// messages make up the reply turn. Harness lines (the meter line and notes)
// are not shown.
func (a *app) turnsFromStore(c *conversation, st *transcript.Store) []*turn {
	items := st.ItemsCopy()
	var out []*turn
	var reply *turn
	at := c.began
	if at.IsZero() {
		at = time.Now()
	}
	newTurn := func(mine bool) *turn {
		a.ids++
		t := &turn{
			id:    a.ids,
			conv:  c.id,
			mine:  mine,
			text:  ui.NewSignal(""),
			done:  ui.NewSignal(true),
			err:   ui.NewSignal(""),
			steps: ui.NewSignalFunc[[]*step](nil, nil),
			began: at,
			store: st,
		}
		if mine {
			t.done.Set(true)
		}
		return t
	}
	for _, m := range items {
		if m == nil {
			continue
		}
		switch m.Role {
		case message.RoleUser:
			text := strings.TrimSpace(m.Contents.Text())
			if text == "" || strings.HasPrefix(text, "[harness] ") {
				continue
			}
			text = stripContextBlock(text)
			if strings.TrimSpace(text) == "" {
				continue
			}
			reply = nil
			t := newTurn(true)
			t.text.Set(text)
			out = append(out, t)
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v == nil || v.Text == "" {
						continue
					}
					if reply == nil {
						reply = newTurn(false)
						out = append(out, reply)
					}
					reply.text.Set(reply.text.Peek() + v.Text)
				case *message.FunctionCallContent:
					if v == nil {
						continue
					}
					if reply == nil {
						reply = newTurn(false)
						out = append(out, reply)
					}
					a.ids++
					stp := &step{
						id:      a.ids,
						callID:  v.CallID,
						started: at,
						doneAt:  at,
						done:    ui.NewSignal(true),
					}
					stp.lead, stp.strong, stp.tail = describeCall(v.Name, v.Arguments)
					reply.steps.Update(func(ss []*step) []*step { return append(ss, stp) })
				}
			}
		}
	}
	return out
}

// stripContextBlock drops the <context> block a first message carries, so
// the bubble shows what the person typed.
func stripContextBlock(text string) string {
	if !strings.HasPrefix(text, "<context>") {
		return text
	}
	const end = "</context>"
	i := strings.Index(text, end)
	if i < 0 {
		return text
	}
	return strings.TrimLeft(text[i+len(end):], "\r\n")
}

// fillMeta writes the chat's name, project, model and trust into a meta.
func (a *app) fillMeta(c *conversation, m *transcript.Meta) {
	if c == nil || m == nil {
		return
	}
	if c.title != nil {
		m.Title = c.title.Peek()
	}
	m.ProjectPath = ""
	m.Cwd = homeDir()
	m.Trusted = true
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		m.ProjectPath = p.path
		m.Cwd = p.path
		m.Trusted = p.trusted
	}
	m.Pinned = c.pinned
	m.Provider = "openai"
	m.Model = a.cfg.Model
	if m.CreatedAt.IsZero() {
		m.CreatedAt = c.began
	}
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = time.Now()
	}
}

// persistMeta writes the chat's name, project and pinning into its
// meta.json, when the chat has a folder on disk already.
func (a *app) persistMeta(c *conversation) {
	if c == nil {
		return
	}
	st := c.store
	if st == nil {
		if c.sid == "" {
			return
		}
		dir, err := transcript.SessionDir(c.sid)
		if err != nil {
			return
		}
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); err != nil {
			return
		}
		st = a.ensureStore(c)
	}
	if st == nil {
		return
	}
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
}

// lastActive is when a chat last changed: its transcript's update time, or
// when it began if it has none.
func (a *app) lastActive(c *conversation) time.Time {
	if c == nil {
		return time.Time{}
	}
	if c.store != nil {
		if m := c.store.MetaCopy(); !m.UpdatedAt.IsZero() {
			return m.UpdatedAt
		}
	}
	if c.sid != "" {
		if dir, err := transcript.SessionDir(c.sid); err == nil {
			if m, err := session.Read(dir); err == nil && !m.UpdatedAt.IsZero() {
				return m.UpdatedAt
			}
		}
	}
	return c.began
}

// clearChat empties the chat on show: its transcript, its turns and the
// agent's memory of it.
func (a *app) clearChat() {
	c := a.cur
	if c == nil {
		return
	}
	if c.busy {
		a.notice("/clear", "Stop the run first: /clear works on a chat at rest.")
		return
	}
	if sess := a.model.forgetSession(c.id); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	if st := a.ensureStore(c); st != nil {
		st.Reset()
		st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
		_ = session.AppendEvent(st.Dir(), session.Event{Type: "clear"})
	}
	c.turns = nil
	c.hydrated = true
	a.turns.Set(nil)
	a.notice("/clear", "Cleared this chat: its transcript and history start again.")
}

// resumeCommand switches to another chat: the most recently active one other
// than the chat on show when no argument is given, or the chat whose id or
// name matches the argument.
func (a *app) resumeCommand(arg string) {
	arg = strings.TrimSpace(arg)
	arg = strings.Trim(arg, `"`)
	var target *conversation
	if arg == "" {
		var latest time.Time
		for _, c := range a.convs.Peek() {
			if c == a.cur || !a.hasTranscript(c) {
				continue
			}
			at := a.lastActive(c)
			if target == nil || at.After(latest) {
				target, latest = c, at
			}
		}
		if target == nil {
			a.notice("/resume", "No other chat to resume.")
			return
		}
	} else {
		low := strings.ToLower(arg)
		for _, c := range a.convs.Peek() {
			if c.sid == arg || strings.HasPrefix(strings.ToLower(c.sid), low) ||
				strings.Contains(strings.ToLower(c.title.Peek()), low) {
				target = c
				break
			}
		}
		if target == nil {
			a.notice("/resume", fmt.Sprintf("No chat matches %q.", arg))
			return
		}
	}
	a.openConversation(target)
}

// forkChat copies the chat on show into a new chat of its own: the copy has
// the same transcript and turns, and changing either afterwards leaves the
// other alone.
func (a *app) forkChat() {
	c := a.cur
	if c == nil {
		return
	}
	if c.busy {
		a.notice("/fork", "Stop the run first: /fork copies a chat at rest.")
		return
	}
	if !a.hasTranscript(c) {
		a.notice("/fork", "Nothing to fork yet: send a message in this chat first.")
		return
	}
	a.convSeq++
	info, err := session.Fork(a.sessionRoot(), c.sid, session.NewID(a.convSeq))
	if err != nil {
		a.notice("/fork", "Could not fork this chat: "+err.Error())
		return
	}
	a.convSeq++
	nc := &conversation{
		id:    a.convSeq,
		sid:   info.ID,
		proj:  c.proj,
		title: ui.NewSignal(info.Meta.Title),
		began: time.Now(),
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		return append([]*conversation{nc}, cs...)
	})
	a.refreshChats()
	a.openConversation(nc)
	if a.c != nil {
		a.c.Toast("Forked to a new chat")
	}
}

// renameCommand names the chat on show.
func (a *app) renameCommand(arg string) {
	c := a.cur
	if c == nil {
		return
	}
	name := strings.TrimSpace(arg)
	if name == "" {
		a.notice("/rename", "Usage: /rename <new name> — names the chat on show.")
		return
	}
	c.title.Set(name)
	a.persistMeta(c)
	if c.store != nil {
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "rename", Text: name})
	}
	if a.c != nil {
		a.c.Toast("Renamed chat")
	}
}

// undoFiles takes back the file changes of the chat's newest turn that kept
// copies: every write_file and edit_file of that turn is restored, so the
// files are byte for byte what they were before the turn.
func (a *app) undoFiles() {
	c := a.cur
	if c == nil {
		return
	}
	if c.busy {
		a.notice("/undo", "Stop the run first: /undo restores files between turns.")
		return
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	res, ok, err := h.UndoLast(c.sid)
	if err != nil {
		a.notice("/undo", "Could not restore the files: "+err.Error())
		return
	}
	if !ok {
		a.notice("/undo", "Nothing to undo: this chat has no kept file changes.")
		return
	}
	seen := map[string]bool{}
	names := make([]string, 0, len(res.Restored))
	for _, p := range res.Restored {
		if seen[p] {
			continue
		}
		seen[p] = true
		names = append(names, p)
	}
	msg := fmt.Sprintf("Restored %d file(s) to how they were before turn %d: %s", len(names), res.Turn, strings.Join(names, ", "))
	if c.store != nil {
		c.store.Note(fmt.Sprintf("[harness] the user undid the file changes of turn %d (%s).", res.Turn, strings.Join(names, ", ")))
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "undo", Turn: res.Turn, Text: strings.Join(names, ", ")})
	}
	a.notice("/undo", msg)
}
