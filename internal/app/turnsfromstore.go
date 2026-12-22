// Rebuilding a chat's turns from its transcript: the text, reasoning and
// tool steps the window shows when a chat is opened again.
package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// turnsFromStore rebuilds the window's turns from a transcript: each user
// message opens a turn, and the assistant's text and steps between two user
// messages make up the reply turn. Harness lines (the meter line and notes)
// are not shown.
func (a *app) turnsFromStore(c *conversation, st *transcript.Store) []*turn {
	items := st.ItemsCopy()
	var out []*turn
	var reply *turn
	// The folder a file call's relative path resolves in: the chat's
	// project, or the default workspace folder for a chat without one.
	root := a.chatRoot(c)
	// Calls that make a file wait here for their result: only a call that
	// worked shows as an artifact. ask_user calls wait here for the line
	// under their step saying what the person chose.
	pending := map[string]artifactCall{}
	askSteps := map[string]*step{}
	callSteps := map[string]*step{}
	// One scan per file: a file touched in several turns shares the list.
	versions := map[string][]artifactVersion{}
	at := c.began
	if at.IsZero() {
		at = time.Now()
	}
	// Turn numbers for the saved reasoning: the transcript may start after a
	// compaction, so the displayed prompts count back from the store's last
	// turn.
	shown := 0
	for _, m := range items {
		if m != nil && m.Role == message.RoleUser && shownPrompt(m) != "" {
			shown++
		}
	}
	nextTurn := st.MetaCopy().Turn - shown
	curTurn := 0
	newTurn := func(mine bool) *turn {
		a.ids++
		t := &turn{
			id:        a.ids,
			conv:      c.id,
			mine:      mine,
			text:      ui.NewSignal(""),
			done:      ui.NewSignal(true),
			err:       ui.NewSignal(""),
			steps:     ui.NewSignalFunc[[]*step](nil, nil),
			artifacts: ui.NewSignalFunc[[]*artifact](nil, nil),
			think:     ui.NewSignal(""),
			thinkOpen: ui.NewSignal(false),
			began:     at,
			store:     st,
			feedback:  ui.NewSignal(""),
		}
		if mine {
			t.done.Set(true)
		}
		return t
	}
	replyTo := func() *turn {
		if reply == nil {
			reply = newTurn(false)
			reply.num = curTurn
			reply.usage = st.TurnUsage(curTurn)
			if fb := st.Feedback(curTurn); fb != "" {
				reply.feedback.Set(fb)
			}
			if txt := st.Thinking(curTurn); txt != "" {
				reply.think.Set(txt)
			}
			out = append(out, reply)
		}
		return reply
	}
	for i, m := range items {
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
			pending = map[string]artifactCall{}
			askSteps = map[string]*step{}
			callSteps = map[string]*step{}
			nextTurn++
			curTurn = nextTurn
			t := newTurn(true)
			t.text.Set(text)
			t.start = i
			out = append(out, t)
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v == nil || v.Text == "" {
						continue
					}
					replyTo().text.Set(reply.text.Peek() + v.Text)
				case *message.TextReasoningContent:
					if v == nil || v.Text == "" {
						continue
					}
					replyTo().think.Set(reply.think.Peek() + v.Text)
				case *message.FunctionCallContent:
					if v == nil {
						continue
					}
					replyTo()
					a.ids++
					stp := &step{
						id:      a.ids,
						callID:  v.CallID,
						tool:    v.Name,
						started: at,
						doneAt:  at,
						done:    ui.NewSignal(true),
						note:    ui.NewSignal(""),
						open:    ui.NewSignal(false),
						detail:  ui.NewSignal(stepDetail{}),
					}
					stp.lead, stp.strong, stp.tail = describeCall(v.Name, v.Arguments)
					stp.detail.Set(callDetail(root, v.Name, v.Arguments, ""))
					reply.steps.Update(func(ss []*step) []*step { return append(ss, stp) })
					callSteps[v.CallID] = stp
					if isArtifactTool(v.Name) {
						pending[v.CallID] = artifactCall{tool: v.Name, args: v.Arguments}
					}
					if v.Name == "ask_user" {
						askSteps[v.CallID] = stp
					}
				}
			}
		case message.RoleTool:
			for _, ct := range m.Contents {
				fr, ok := ct.(*message.FunctionResultContent)
				if !ok || fr == nil {
					continue
				}
				if stp, ok := callSteps[fr.CallID]; ok {
					stp.detail.Update(func(d stepDetail) stepDetail {
						d.Result = resultText(fr.Result)
						return d
					})
				}
				call, ok := pending[fr.CallID]
				if !ok {
					if stp, ok := askSteps[fr.CallID]; ok {
						delete(askSteps, fr.CallID)
						stp.note.Set(askChoiceNote(resultText(fr.Result)))
					}
					continue
				}
				delete(pending, fr.CallID)
				art := artifactFromCall(call.tool, call.args, resultText(fr.Result), root)
				if art == nil {
					continue
				}
				replyTo()
				a.ids++
				art.id = a.ids
				// A reopened chat shows the same version buttons as a live one.
				if vs, ok := versions[art.path]; ok {
					art.versions = vs
				} else {
					art.versions = a.artifactVersions(reply, art.path)
					versions[art.path] = art.versions
				}
				reply.artifacts.Update(func(list []*artifact) []*artifact {
					// A file touched twice in one turn keeps one card, as
					// when the turn runs live, still saying it was created
					// when the turn made it.
					for i, old := range list {
						if old.path == art.path {
							art.id = old.id
							if old.action == "Created" {
								art.action = "Created"
							}
							list[i] = art
							return list
						}
					}
					return append(list, art)
				})
			}
		}
	}
	// A transcript.json that could not be read at startup was repaired from
	// the last good copy (or kept aside): say so once in the chat, so an
	// empty-looking chat is never silent about what happened.
	if note := st.Recovered(); note != "" {
		t := newTurn(false)
		t.text.Set(note)
		out = append(out, t)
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

// shownPrompt is the text a user message shows, or "" for a message the
// window does not show (empty, harness note or only a context block).
func shownPrompt(m *message.Message) string {
	text := strings.TrimSpace(m.Contents.Text())
	if text == "" || strings.HasPrefix(text, "[harness] ") {
		return ""
	}
	return strings.TrimSpace(stripContextBlock(text))
}
