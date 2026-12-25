// Source levels: who stated a note, and the write gate that follows from
// it. A note the person stated (user) outranks a note distilled from a tool
// result (tool), which outranks the model's own summary (assistant). A write
// may only replace a note of the same or a higher source, so a model or tool
// write never overwrites or merges a note the person stated; such writes are
// refused and counted.
package memory

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

const (
	// SourceUser is a note the person stated: /remember, the memory editor,
	// a hand-written note file.
	SourceUser = "user"
	// SourceTool is a note distilled from a tool result.
	SourceTool = "tool"
	// SourceAssistant is a note the model wrote from its own reasoning. It
	// is the default for a write that names no source.
	SourceAssistant = "assistant"
)

// Sources are the accepted values of a note's source field.
var Sources = []string{SourceUser, SourceTool, SourceAssistant}

// ErrSourceLocked is wrapped by the error a write returns when it tries to
// replace a note of a higher source.
var ErrSourceLocked = errors.New("source locked")

// ValidSource reports whether s is a known source.
func ValidSource(s string) bool {
	for _, k := range Sources {
		if s == k {
			return true
		}
	}
	return false
}

// sourceRank orders the sources: user > tool > assistant. An unknown source
// ranks lowest, so it can never replace a known one.
func sourceRank(s string) int {
	switch s {
	case SourceUser:
		return 3
	case SourceTool:
		return 2
	case SourceAssistant:
		return 1
	}
	return 0
}

// NormalizeWriteSource reads the source argument of a model or tool write.
// Empty means assistant (the model wrote it); "tool" is accepted for a note
// distilled from a tool result; "user" is refused, because only the person
// creates a user note (/remember, the memory editor, a hand-written file).
func NormalizeWriteSource(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", SourceAssistant:
		return SourceAssistant, nil
	case SourceTool:
		return SourceTool, nil
	case SourceUser:
		return "", errors.New(`memory source "user" is reserved for the person: save the note as "assistant" or "tool", or the person can save it with /remember`)
	}
	return "", fmt.Errorf("unknown memory source %q: use \"assistant\" or \"tool\"", s)
}

// rejectedWrites counts the writes this process refused at the source gate.
var rejectedWrites atomic.Int64

// RejectedWrites is how many writes this process refused because they tried
// to replace a note of a higher source: a model or tool write over a note
// the person stated, or an assistant write over a tool-sourced note.
func RejectedWrites() int64 { return rejectedWrites.Load() }

// checkSource refuses a write whose source ranks below the note's current
// source and counts the refusal.
func checkSource(prev Entry, next string) error {
	if sourceRank(next) >= sourceRank(prev.Source) {
		return nil
	}
	rejectedWrites.Add(1)
	return fmt.Errorf("%w: memory %q is source: %s, so a %s write cannot overwrite or merge it (user > tool > assistant); write a new note name instead, or the person can update it with /remember or the memory editor",
		ErrSourceLocked, prev.Name, prev.Source, next)
}
