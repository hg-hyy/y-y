package session

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// RepairMode is how a tool call left without a result is repaired.
type RepairMode int

const (
	// RepairNote keeps the call and adds a tool result saying the call has no
	// result, so the model knows what happened to it.
	RepairNote RepairMode = iota
	// RepairDrop removes the call from the assistant message, and the message
	// itself when it holds nothing else.
	RepairDrop
)

// noResultText is the result a repaired call gets in RepairNote mode.
func noResultText(name string) string {
	if name == "" {
		return "[harness] this tool call has no result"
	}
	return "[harness] this tool call has no result: " + name
}

// Repair opens the session folder's transcript and fixes any tool call that
// has no result, so a half-written snapshot from a crash is never sent to the
// model. It reports whether the transcript changed.
func Repair(dir string) (bool, error) {
	if dir == "" {
		return false, nil
	}
	path := filepath.Join(dir, "transcript.json")
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	st, err := transcript.Open(dir)
	if err != nil {
		return false, err
	}
	out, changed := RepairItems(st.Items)
	if !changed {
		return false, nil
	}
	if err := st.ReplaceItems(out); err != nil {
		return false, err
	}
	return true, nil
}

// RepairItems fixes unanswered tool calls with RepairNote.
func RepairItems(items []*message.Message) ([]*message.Message, bool) {
	return RepairItemsWith(items, RepairNote)
}

type callRef struct {
	id   string
	name string
}

// RepairItemsWith fixes unanswered tool calls: every FunctionCallContent
// must be followed, before any other message, by a FunctionResultContent with
// the same CallID. A missing result is added (RepairNote) or the call is
// dropped (RepairDrop); a result whose call is not open is dropped. The
// original slice is not changed.
func RepairItemsWith(items []*message.Message, mode RepairMode) ([]*message.Message, bool) {
	out := make([]*message.Message, 0, len(items))
	changed := false
	for i := 0; i < len(items); {
		m := items[i]
		if m == nil {
			changed = true
			i++
			continue
		}
		calls := callsOf(m)
		if len(calls) == 0 {
			cleaned, dropped := stripStrayResults(m)
			if dropped {
				changed = true
			}
			if cleaned != nil {
				out = append(out, cleaned)
			}
			i++
			continue
		}
		// The results of these calls sit in the messages right after the
		// assistant's: anything else starts a new block.
		j := i + 1
		var block []*message.Message
		for j < len(items) {
			bm := items[j]
			if bm == nil || len(callsOf(bm)) > 0 || !hasResults(bm) {
				break
			}
			block = append(block, bm)
			j++
		}
		known := make(map[string]bool, len(calls))
		for _, c := range calls {
			known[c.id] = true
		}
		satisfied := map[string]bool{}
		keptBlock := make([]*message.Message, 0, len(block))
		for _, bm := range block {
			kept := make(message.Contents, 0, len(bm.Contents))
			for _, c := range bm.Contents {
				rc, ok := c.(*message.FunctionResultContent)
				if !ok || rc == nil {
					kept = append(kept, c)
					continue
				}
				if known[rc.CallID] && !satisfied[rc.CallID] {
					satisfied[rc.CallID] = true
					kept = append(kept, c)
				} else {
					changed = true
				}
			}
			if len(kept) == 0 {
				changed = true
				continue
			}
			if len(kept) != len(bm.Contents) {
				cl := bm.Clone()
				cl.Contents = kept
				keptBlock = append(keptBlock, cl)
				changed = true
				continue
			}
			keptBlock = append(keptBlock, bm)
		}
		var missing []callRef
		for _, c := range calls {
			if !satisfied[c.id] {
				missing = append(missing, c)
			}
		}
		if len(missing) == 0 {
			out = append(out, m)
			out = append(out, keptBlock...)
			i = j
			continue
		}
		changed = true
		if mode == RepairDrop {
			if cl := withoutCalls(m, missing); cl != nil {
				out = append(out, cl)
			}
			out = append(out, keptBlock...)
		} else {
			out = append(out, m)
			out = append(out, keptBlock...)
			for _, c := range missing {
				out = append(out, &message.Message{
					Role: message.RoleTool,
					Contents: message.Contents{&message.FunctionResultContent{
						CallID: c.id,
						Result: noResultText(c.name),
					}},
				})
			}
		}
		i = j
	}
	return out, changed
}

// callsOf returns the function calls of a message in order.
func callsOf(m *message.Message) []callRef {
	if m == nil {
		return nil
	}
	var out []callRef
	for _, c := range m.Contents {
		if fc, ok := c.(*message.FunctionCallContent); ok && fc != nil {
			out = append(out, callRef{id: fc.CallID, name: fc.Name})
		}
	}
	return out
}

func hasResults(m *message.Message) bool {
	if m == nil {
		return false
	}
	for _, c := range m.Contents {
		if rc, ok := c.(*message.FunctionResultContent); ok && rc != nil {
			return true
		}
	}
	return false
}

// stripStrayResults removes function results from a message that is not
// right after their call. It returns the cleaned message, or nil when the
// message held nothing else.
func stripStrayResults(m *message.Message) (*message.Message, bool) {
	if !hasResults(m) {
		return m, false
	}
	kept := make(message.Contents, 0, len(m.Contents))
	for _, c := range m.Contents {
		if rc, ok := c.(*message.FunctionResultContent); ok && rc != nil {
			continue
		}
		kept = append(kept, c)
	}
	if len(kept) == 0 {
		return nil, true
	}
	cl := m.Clone()
	cl.Contents = kept
	return cl, true
}

// withoutCalls returns a copy of m without the given calls; nil when nothing
// is left.
func withoutCalls(m *message.Message, missing []callRef) *message.Message {
	drop := make(map[string]bool, len(missing))
	for _, c := range missing {
		drop[c.id] = true
	}
	kept := make(message.Contents, 0, len(m.Contents))
	for _, c := range m.Contents {
		if fc, ok := c.(*message.FunctionCallContent); ok && fc != nil && drop[fc.CallID] {
			continue
		}
		kept = append(kept, c)
	}
	if len(kept) == 0 {
		return nil
	}
	cl := m.Clone()
	cl.Contents = kept
	return cl
}

// NoResultText is the wording a repaired call's result carries.
func NoResultText(name string) string { return noResultText(name) }
