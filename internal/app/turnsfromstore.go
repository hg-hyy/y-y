// Rebuilding a chat's turns from its transcript: the text, reasoning and
// tool steps the window shows when a chat is opened again.
package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/shown"
	"yy/internal/transcript"
)

// hydrateView is what rebuilding a chat's turns needs from the chat and the
// window, taken before the transcript finishes loading in the background, so
// the rebuild on the window's thread does not read the chat after it changed.
type hydrateView struct {
	conv     int
	began    time.Time
	root     string
	worktree string
}

// turnsFromStore rebuilds the window's turns from a transcript: each user
// message opens a turn, and the assistant's text and steps between two user
// messages make up the reply turn. Harness lines (the meter line and notes)
// are not shown.
func (a *app) turnsFromStore(c *conversation, st *transcript.Store) []*turn {
	return a.turnsFromStoreIn(hydrateView{
		conv:     c.id,
		began:    c.began,
		root:     a.chatRoot(c),
		worktree: c.worktree,
	}, st)
}

// turnsFromStoreIn is turnsFromStore over a snapshot taken before the
// transcript finished loading in the background. It creates and fills the
// turns' ui signals, so it runs on the window's thread only.
func (a *app) turnsFromStoreIn(view hydrateView, st *transcript.Store) []*turn {
	items := st.ItemsCopy()
	var out []*turn
	var reply *turn
	// The folder a file call's relative path resolves in: the chat's
	// project, or the default workspace folder for a chat without one.
	root := view.root
	// Calls that make a file wait here for their result: only a call that
	// worked shows as an artifact. ask_user calls wait here for the line
	// under their step saying what the person chose.
	pending := map[string]artifactCall{}
	askSteps := map[string]*step{}
	callSteps := map[string]*step{}
	// One scan per file: a file touched in several turns shares the list.
	versions := map[string][]artifactVersion{}
	// The chat's snapshots are listed once for every artifact card, not
	// once per file.
	var snaps *artifactSnapshotSet
	snapsTried := false
	// Per-turn usage, ratings and reasoning are read once for the chat.
	usage, feedback, thinking := st.TurnSides()
	var textBuf, thinkBuf strings.Builder
	// The steps and artifacts of the reply being built wait in plain slices
	// and are published once when the reply is flushed, so a turn with many
	// calls does not copy its signal slice on every call.
	var stepsBuf []*step
	var artsBuf []*artifact
	flushReply := func() {
		if reply == nil {
			return
		}
		reply.text.Set(textBuf.String())
		reply.think.Set(thinkBuf.String())
		reply.steps.Set(stepsBuf)
		reply.artifacts.Set(artsBuf)
		stepsBuf, artsBuf = nil, nil
	}
	at := view.began
	if at.IsZero() {
		at = time.Now()
	}
	// Turn numbers are the search's: the shown prompts counted back from
	// the store's last turn. keys is the store key of each turn (the
	// number its "[harness] turn N" meter line carries), 0 for a turn that
	// was interrupted before the store counted it.
	nums := turnNumbers(items, st.MetaCopy().Turn)
	keys := make([]int, len(items))
	meters := 0
	turnStart := 0
	for i, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		raw := strings.TrimSpace(m.Contents.Text())
		if n, ok := meterTurnNumber(raw); ok {
			meters++
			for j := turnStart; j <= i; j++ {
				keys[j] = n
			}
			turnStart = i + 1
			continue
		}
		if shownPrompt(m) != "" {
			turnStart = i
		}
	}
	newTurn := func(mine bool) *turn {
		t := &turn{
			id:        a.nextID(),
			conv:      view.conv,
			mine:      mine,
			text:      ui.NewSignal(""),
			done:      ui.NewSignal(true),
			err:       ui.NewSignal(""),
			steps:     ui.NewSignalFunc[[]*step](nil, nil),
			artifacts: ui.NewSignalFunc[[]*artifact](nil, nil),
			shots:     ui.NewSignalFunc[[]*attachment](nil, nil),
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
	replyTo := func(i int) *turn {
		if reply == nil {
			reply = newTurn(false)
			reply.num = nums[i]
			key := keys[i]
			if key == 0 && meters == 0 {
				// A transcript from before meter lines: its turns carry
				// their records under their own number.
				key = reply.num
			}
			reply.storeKey = key
			sk := ""
			if key > 0 {
				sk = strconv.Itoa(key)
			}
			reply.usage = usage[sk]
			if fb := feedback[sk]; fb != "" {
				reply.feedback.Set(fb)
			}
			textBuf.Reset()
			thinkBuf.Reset()
			if txt := thinking[sk]; txt != "" {
				thinkBuf.WriteString(txt)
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
			raw := strings.TrimSpace(m.Contents.Text())
			if raw == "" || strings.HasPrefix(raw, "[harness] ") {
				continue
			}
			if shownPrompt(m) == "" {
				continue
			}
			flushReply()
			reply = nil
			pending = map[string]artifactCall{}
			askSteps = map[string]*step{}
			callSteps = map[string]*step{}
			t := newTurn(true)
			t.num = nums[i]
			t.text.Set(transcript.UserText(m))
			t.start = i
			out = append(out, t)
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v == nil || v.Text == "" {
						continue
					}
					text := shown.AssistantText(v.Text)
					if text == "" {
						continue
					}
					replyTo(i)
					textBuf.WriteString(text)
				case *message.TextReasoningContent:
					if v == nil || v.Text == "" {
						continue
					}
					replyTo(i)
					thinkBuf.WriteString(v.Text)
				case *message.FunctionCallContent:
					if v == nil {
						continue
					}
					replyTo(i)
					stp := &step{
						id:      a.nextID(),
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
					stp.detail.Set(callDetailLazy(root, v.Name, v.Arguments, ""))
					stepsBuf = append(stepsBuf, stp)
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
				replyTo(i)
				art.id = a.nextID()
				// A reopened chat shows the same version buttons as a live one.
				if vs, ok := versions[art.path]; ok {
					art.versions = vs
				} else {
					if !snapsTried {
						snapsTried = true
						snaps = artifactSnapshotSetFor(reply, view.worktree)
					}
					art.versions = a.artifactVersionsIn(reply, art.path, snaps)
					versions[art.path] = art.versions
				}
				// A file touched twice in one turn keeps one card, as when
				// the turn runs live, still saying it was created when the
				// turn made it.
				kept := false
				for i, old := range artsBuf {
					if old.path == art.path {
						art.id = old.id
						if old.action == "Created" {
							art.action = "Created"
						}
						artsBuf[i] = art
						kept = true
						break
					}
				}
				if !kept {
					artsBuf = append(artsBuf, art)
				}
			}
		}
	}
	flushReply()
	// A transcript.json that could not be read at startup was repaired from
	// the last good copy (or kept aside): say so once in the chat, so an
	// empty-looking chat is never silent about what happened.
	if note := st.Recovered(); note != "" {
		t := newTurn(false)
		t.text.Set(note)
		out = append(out, t)
	}
	// A turn still open in state.json was interrupted by a crash or a kill:
	// show it at the end of the chat with a Continue button instead of
	// leaving the person to guess why the last answer stops mid-way.
	if state, err := session.LoadState(st.Dir()); err == nil && state != nil && state.Open {
		t := newTurn(false)
		t.note = ui.NewSignal(interruptedNotice(state))
		t.outcome = ui.NewSignal(string(outcomeInterrupted))
		out = append(out, t)
	}
	// A plan still marked running in the chat's orchestration folder was cut
	// off by the restart: mark it interrupted once and say so in the chat.
	for _, note := range markInterruptedOrchestrations(st.Dir()) {
		t := newTurn(false)
		t.note = ui.NewSignal(note)
		out = append(out, t)
	}
	// Background commands cut off by the restart are named once too.
	for _, note := range taskInterruptionNotices(st.Dir()) {
		t := newTurn(false)
		t.note = ui.NewSignal(note)
		out = append(out, t)
	}
	return out
}

// stripContextBlock drops the <context> block a first message carries, so
// the bubble shows what the person typed.
func stripContextBlock(text string) string { return transcript.StripContextBlock(text) }

// shownPrompt is the text a user message shows, or "" for a message the
// window does not show (empty, harness note or only a context block).
func shownPrompt(m *message.Message) string { return transcript.ShownPrompt(m) }

// meterTurnNumber reads the completed turn number a "[harness] turn N | …"
// meter line carries; false for any other text.
func meterTurnNumber(text string) (int, bool) {
	const prefix = "[harness] turn "
	if !strings.HasPrefix(text, prefix) {
		return 0, false
	}
	rest := text[len(prefix):]
	if i := strings.IndexAny(rest, " |"); i >= 0 {
		rest = rest[:i]
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
