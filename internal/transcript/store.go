// Package transcript keeps a conversation's transcript.json, the file the
// model owns: the framework writes it after every call, and when the file
// changes between calls the model's version is what gets sent next. A small
// meta.json beside it holds the turn counter and the token totals the meter
// line is built from.
package transcript

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/models"
	"yy/internal/yyhome"
)

const (
	transcriptFile = "transcript.json"
	lastGoodFile   = "transcript.last_good.json"
	metaFile       = "meta.json"
)

// Meta is what meta.json keeps: the session's name and place, the transcript
// fingerprint, the turn count and the token totals shown in the meter line.
type Meta struct {
	TranscriptSHA         string  `json:"transcript_sha"`
	TranscriptEditPending bool    `json:"transcript_edit_pending"`
	TranscriptEdits       int     `json:"transcript_edits"`
	Turn                  int     `json:"turn"`
	ModelCalls            int     `json:"model_calls"`
	InputTokens           int64   `json:"input_tokens"`
	OutputTokens          int64   `json:"output_tokens"`
	CachedTokens          int64   `json:"cached_tokens"`
	ReasoningTokens       int64   `json:"reasoning_tokens"`
	LastContextTokens     int64   `json:"last_context_tokens"`
	CostUSD               float64 `json:"cost_usd"`
	CostMicros            int64   `json:"cost_micros,omitempty"`
	CostKnown             bool    `json:"cost_known"`
	ElapsedSeconds        float64 `json:"elapsed_s"`

	// Session metadata, filled by the app when a chat is created or changed,
	// so the list of chats comes back after a restart.
	Title       string `json:"title,omitempty"`
	ProjectPath string `json:"project_path,omitempty"`
	Pinned      bool   `json:"pinned,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
	Trusted     bool   `json:"trusted"`
	// Worktree is the git worktree this chat works in, when /worktree made
	// one, WorktreeBranch the branch yy created for it and WorktreeBase the
	// base it was created from (HEAD when none was named).
	Worktree       string `json:"worktree,omitempty"`
	WorktreeBranch string `json:"worktree_branch,omitempty"`
	WorktreeBase   string `json:"worktree_base,omitempty"`
	// Side marks a side chat: an ephemeral read-only conversation beside a
	// main chat, deleted when it closes and never restored after a restart.
	Side      bool      `json:"side,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// Sig is the HMAC yy writes over the meta. A meta.json without a valid
	// signature was rewritten by something other than yy: its path and trust
	// fields are dropped on read.
	Sig string `json:"sig,omitempty"`
}

// Store is one conversation's transcript and meta, held in memory and written
// to its directory.
type Store struct {
	mu  sync.Mutex
	dir string

	// Items is the transcript as the model will see it next: history plus
	// everything sent and received in this turn so far.
	Items []*message.Message
	// SavedLen is how many leading items were in the last loaded or written
	// transcript.json; Items[SavedLen:] is this turn's unsaved tail.
	SavedLen int
	// SHA is the fingerprint of the transcript.json last read or written.
	SHA string
	// EditedPending is true after an external edit was adopted, until a model
	// call accepts it.
	EditedPending bool
	Meta          Meta

	// pending notes wait for the next request; inflight notes are being sent
	// with the current request and are stored after its request messages.
	pending  []string
	inflight []*message.Message
	// lastRequest is what Invoking was asked to send, so a rejected edit can
	// be retried with the same messages.
	lastRequest []*message.Message
	started     time.Time

	// prices is the model price table used to cost each call.
	prices models.Table

	// recovered describes a transcript.json that Open could not read and
	// repaired (or set aside), so the window can show what happened; empty
	// when the transcript loaded normally.
	recovered string
}

// Open loads the store in dir, making the directory when needed. A missing
// transcript is an empty one. A transcript that cannot be parsed is not
// opened as an empty chat: the last good copy is put back (or the unreadable
// file is kept aside), and Recovered says so.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, started: time.Now(), prices: models.Load()}
	if m, err := ReadMeta(dir); err == nil {
		s.Meta = m
		if s.Meta.CostKnown && s.Meta.CostMicros == 0 && s.Meta.CostUSD > 0 {
			s.Meta.CostMicros = int64(math.Round(s.Meta.CostUSD * 1e6))
		}
	}
	path := filepath.Join(dir, transcriptFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.recoverCorrupt(err)
		}
		return s, nil
	}
	items, perr := parseItems(raw)
	if perr != nil {
		s.recoverCorrupt(perr)
		return s, nil
	}
	s.Items = items
	s.SavedLen = len(items)
	s.SHA = hash(raw)
	s.Meta.TranscriptSHA = s.SHA
	return s, nil
}

// Recovered is the message describing a transcript.json that Open could not
// read and repaired (or set aside), or "" when it loaded normally.
func (s *Store) Recovered() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recovered
}

// recoverCorrupt handles a transcript.json that cannot be read or parsed: it
// puts back transcript.last_good.json when there is one, and otherwise keeps
// the unreadable file aside as transcript.corrupt.json so the next save does
// not destroy it. Either way the store carries a note the window shows and
// the model receives on its next call.
func (s *Store) recoverCorrupt(cause error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, lastGoodFile))
	if err == nil {
		if items, perr := parseItems(raw); perr == nil {
			s.Items = items
			s.SavedLen = len(items)
			s.EditedPending = false
			s.Meta.TranscriptEditPending = false
			s.SHA = hash(raw)
			s.Meta.TranscriptSHA = s.SHA
			s.saveMetaLocked()
			// Put the good copy back so the next save builds on it and the
			// window does not open empty next time.
			_ = writeAtomic(s.Path(), raw)
			s.recovered = fmt.Sprintf("transcript.json could not be read (%s); the chat history was restored from the last good copy (%d items).", cause, len(items))
			s.pending = append(s.pending, "[harness] "+s.recovered)
			return
		}
	}
	const kept = "transcript.corrupt.json"
	if data, rerr := os.ReadFile(s.Path()); rerr == nil {
		_ = writeAtomic(filepath.Join(s.dir, kept), data)
		_ = os.Remove(s.Path())
		s.SHA = ""
		s.Meta.TranscriptSHA = ""
		s.saveMetaLocked()
		s.recovered = fmt.Sprintf("transcript.json could not be read (%s) and there is no last good copy; the chat opened empty and the unreadable file was kept as %s.", cause, kept)
	} else {
		s.recovered = fmt.Sprintf("transcript.json could not be read (%s); the chat opened empty.", cause)
	}
	s.pending = append(s.pending, "[harness] "+s.recovered)
}

// Path is the transcript.json the model may edit.
func (s *Store) Path() string {
	return filepath.Join(s.dir, transcriptFile)
}

// MetaCopy returns a copy of the store's meta.
func (s *Store) MetaCopy() Meta {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Meta
}

// ReplaceItems replaces the transcript with repaired items and writes it as
// the accepted transcript.
func (s *Store) ReplaceItems(items []*message.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items = items
	s.SavedLen = len(items)
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	s.saveTranscriptLocked(true)
}

// Compact replaces the transcript with a summarized history, updates the
// context estimate and writes it as the accepted transcript. It returns the
// new estimate.
func (s *Store) Compact(items []*message.Message) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items = append([]*message.Message(nil), items...)
	s.SavedLen = len(s.Items)
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	s.Meta.LastContextTokens = estimateTokens(s.Items)
	s.saveTranscriptLocked(true)
	return s.Meta.LastContextTokens
}

// Dir is the store's directory.
func (s *Store) Dir() string {
	return s.dir
}

// ItemsCopy returns a copy of the transcript's items, safe to read while a
// run appends to them. An external edit of transcript.json is adopted first,
// so a reader that summarizes or shows the history sees what the model wrote
// rather than an older copy it would otherwise overwrite.
func (s *Store) ItemsCopy() []*message.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadIfEditedLocked()
	return append([]*message.Message(nil), s.Items...)
}

// Empty reports whether the transcript holds no messages yet, as a fresh
// chat's does: its first message carries the <context> block.
func (s *Store) Empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.Items) == 0
}

// PendingEdit reports whether an external edit was adopted and no model call
// has accepted it yet.
func (s *Store) PendingEdit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.EditedPending
}

// Invoking returns the history followed by the messages of this call and any
// notes waiting to be sent. Before doing so it adopts an external edit of
// transcript.json, if the file changed since it was last read or written.
func (s *Store) Invoking(ctx context.Context, in agent.InvokingContext) ([]*message.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadIfEditedLocked()
	out := make([]*message.Message, 0, len(s.Items)+len(in.Messages)+len(s.pending))
	out = append(out, s.Items...)
	out = append(out, in.Messages...)
	s.inflight = nil
	for _, note := range s.pending {
		s.inflight = append(s.inflight, message.NewText(note))
	}
	s.pending = nil
	out = append(out, s.inflight...)
	s.lastRequest = in.Messages
	return out, nil
}

// Invoked stores what the call sent and what it answered, accounts its usage
// and notes that any adopted edit was accepted. The transcript itself is
// written once a turn ends, so that an edit made mid-turn keeps this turn's
// messages as its tail.
func (s *Store) Invoked(ctx context.Context, in agent.InvokedContext) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.Err != nil {
		s.inflight = nil
		return nil
	}
	s.Items = append(s.Items, withoutUsage(in.RequestMessages)...)
	s.Items = append(s.Items, s.inflight...)
	s.inflight = nil
	s.Items = append(s.Items, withoutUsage(in.ResponseMessages)...)
	s.Meta.ModelCalls++
	s.accountLocked(in.ResponseMessages)
	s.EditedPending = false
	s.saveMetaLocked()
	return nil
}

// DiscardTurn drops what this turn added to the transcript without saving it,
// so a failed or stopped turn leaves no unanswered tool call behind.
func (s *Store) DiscardTurn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.SavedLen
	if n < 0 {
		n = 0
	}
	if n > len(s.Items) {
		n = len(s.Items)
	}
	s.Items = append([]*message.Message(nil), s.Items[:n]...)
	s.pending = nil
	s.inflight = nil
	s.lastRequest = nil
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
}

// StopTurn keeps what a stopped turn had already done: the messages it added,
// the prompt it started with when no model call recorded it yet, and a
// harness note saying the user stopped it. repair pairs tool calls with their
// results first, so the next request never carries an unanswered call. The
// transcript is written as the accepted one.
func (s *Store) StopTurn(prompt, note string, repair func([]*message.Message) []*message.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := s.SavedLen
	if saved < 0 {
		saved = 0
	}
	if saved > len(s.Items) {
		saved = len(s.Items)
	}
	items := append([]*message.Message(nil), s.Items...)
	if prompt != "" && !hasUserText(items[saved:], prompt) {
		items = append(items, message.NewText(prompt))
	}
	if repair != nil {
		items = repair(items)
	}
	if note != "" {
		items = append(items, message.NewText(note))
	}
	s.Items = items
	s.SavedLen = len(items)
	s.pending = nil
	s.inflight = nil
	s.lastRequest = nil
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	s.Meta.UpdatedAt = time.Now()
	s.saveTranscriptLocked(true)
}

// hasUserText reports whether items carry a user message whose text is text.
func hasUserText(items []*message.Message, text string) bool {
	for _, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		if m.Contents.Text() == text {
			return true
		}
	}
	return false
}

// EndTurn closes a user turn: it counts the turn, appends the meter line to
// the transcript and writes both files. It returns the meter line.
func (s *Store) EndTurn(elapsed time.Duration) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Meta.Turn++
	if elapsed > 0 {
		s.Meta.ElapsedSeconds += elapsed.Seconds()
	}
	s.Meta.UpdatedAt = time.Now()
	line := s.statusLineLocked()
	s.Items = append(s.Items, message.NewText(line))
	s.saveTranscriptLocked(true)
	return line
}

// Note queues a line for the model's next request, like the harness notes.
func (s *Store) Note(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = append(s.pending, text)
}

// AppendNote appends a harness note to the end of the transcript, before the
// meter line EndTurn writes, so the session keeps a record of what a turn
// that ended without an answer did.
func (s *Store) AppendNote(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(text) == "" {
		return
	}
	s.Items = append(s.Items, message.NewText(text))
}

// RetryMessages returns the messages the last Invoking was asked to send.
func (s *Store) RetryMessages() []*message.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*message.Message(nil), s.lastRequest...)
}

// Revert puts back the last accepted transcript after the API rejected an
// edited one. It reports whether there was a last good transcript to restore.
func (s *Store) Revert(reason, detail string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(s.dir, lastGoodFile))
	if err != nil {
		return false
	}
	items, perr := parseItems(raw)
	if perr != nil {
		return false
	}
	s.Items = items
	s.SavedLen = len(items)
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	note := fmt.Sprintf("[harness] the API rejected your edited transcript (%s); the last accepted transcript was restored.", reason)
	if detail = strings.TrimSpace(detail); detail != "" {
		if r := []rune(detail); len(r) > 1500 {
			detail = string(r[:1500])
		}
		note += " Error: " + detail
	}
	s.pending = append(s.pending, note)
	// Write the restored transcript over the rejected edit, so the next call
	// does not adopt the rejected file again.
	s.saveTranscriptLocked(false)
	return true
}

// Reset clears the transcript and its files, as a fresh session.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Items = nil
	s.SavedLen = 0
	s.SHA = ""
	s.EditedPending = false
	s.Meta = Meta{}
	s.pending = nil
	s.inflight = nil
	s.lastRequest = nil
	s.started = time.Now()
	for _, name := range []string{transcriptFile, lastGoodFile, metaFile} {
		_ = os.Remove(filepath.Join(s.dir, name))
	}
}

// Len is how many items the transcript holds, the accepted history and the
// current turn's tail together.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.Items)
}

// Rewind cuts the transcript back to its first n items, keeping them as the
// history: everything from there on is dropped, as when a message is edited
// and answered again. The turn counter and the context estimate follow what
// is left; the spent token totals stay as what was really used. It reports
// whether anything changed.
func (s *Store) Rewind(n int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n < 0 {
		n = 0
	}
	if n > len(s.Items) {
		n = len(s.Items)
	}
	if n == len(s.Items) && !s.EditedPending && len(s.pending) == 0 && len(s.inflight) == 0 {
		return false
	}
	dropped := s.Items[n:]
	s.Items = append([]*message.Message(nil), s.Items[:n]...)
	s.SavedLen = n
	s.pending = nil
	s.inflight = nil
	s.lastRequest = nil
	s.EditedPending = false
	s.Meta.TranscriptEditPending = false
	// Every completed turn left one meter line behind; the turns those lines
	// belonged to are gone with the dropped items, so the counter goes back.
	if turns := meterLines(dropped); turns > 0 {
		s.Meta.Turn -= turns
		if s.Meta.Turn < 0 {
			s.Meta.Turn = 0
		}
	}
	if n == 0 {
		s.SHA = ""
		s.Meta.TranscriptSHA = ""
		s.Meta.LastContextTokens = 0
		for _, name := range []string{transcriptFile, lastGoodFile} {
			_ = os.Remove(filepath.Join(s.dir, name))
		}
		s.saveMetaLocked()
		return true
	}
	s.Meta.LastContextTokens = estimateTokens(s.Items)
	s.saveTranscriptLocked(true)
	return true
}

// meterLines counts the harness meter lines in items, one per completed turn.
func meterLines(items []*message.Message) int {
	n := 0
	for _, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(m.Contents.Text()), "[harness] turn ") {
			n++
		}
	}
	return n
}

// StatusLine is the meter line as it reads now.
func (s *Store) StatusLine() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLineLocked()
}

func (s *Store) statusLineLocked() string {
	m := s.Meta
	cost := ""
	if m.CostKnown {
		if m.CostUSD < 0.01 && m.CostUSD > 0 {
			cost = fmt.Sprintf(" | $%.4f", m.CostUSD)
		} else {
			cost = fmt.Sprintf(" | $%.2f", m.CostUSD)
		}
	}
	return fmt.Sprintf("[harness] turn %d | context %s tokens | total in %s (cached %s) out %s%s | %.1f min elapsed",
		m.Turn, commas(m.LastContextTokens), commas(m.InputTokens), commas(m.CachedTokens), commas(m.OutputTokens), cost, m.ElapsedSeconds/60)
}

// loadIfEditedLocked adopts transcript.json when it differs from the copy last
// read or written. An unreadable edit is ignored and noted; the previous
// transcript stays in use.
func (s *Store) loadIfEditedLocked() {
	path := s.Path()
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	sum := hash(raw)
	if sum == s.SHA {
		return
	}
	items, perr := parseItems(raw)
	if perr != nil {
		s.pending = append(s.pending, fmt.Sprintf("[harness] transcript.json was edited but could not be loaded (%s); the previous transcript is used.", perr))
		s.SHA = sum
		s.Meta.TranscriptSHA = sum
		s.saveMetaLocked()
		return
	}
	tail := s.tailLocked()
	before := s.SavedLen
	s.Items = append(items, tail...)
	s.SavedLen = len(items)
	s.SHA = sum
	s.Meta.TranscriptSHA = sum
	s.EditedPending = true
	s.Meta.TranscriptEditPending = true
	s.Meta.TranscriptEdits++
	kept := ""
	if len(tail) > 0 {
		kept = fmt.Sprintf("; the %d items of the current turn were appended after them", len(tail))
	}
	s.pending = append(s.pending, fmt.Sprintf("[harness] loaded your edited transcript.json (%d -> %d items%s).", before, len(items), kept))
	s.saveMetaLocked()
}

func (s *Store) tailLocked() []*message.Message {
	n := s.SavedLen
	if n < 0 {
		n = 0
	}
	if n > len(s.Items) {
		n = len(s.Items)
	}
	return append([]*message.Message(nil), s.Items[n:]...)
}

// saveTranscriptLocked writes transcript.json atomically, updates the
// fingerprint and, when the transcript is good, keeps a last-good copy.
func (s *Store) saveTranscriptLocked(good bool) {
	payload := struct {
		Items []*message.Message `json:"items"`
	}{Items: s.Items}
	if payload.Items == nil {
		payload.Items = []*message.Message{}
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		applog.Printf("transcript not saved: %v", err)
		return
	}
	raw = append(raw, '\n')
	if err := writeAtomic(s.Path(), raw); err != nil {
		applog.Printf("transcript not saved: %v", err)
		return
	}
	s.SHA = hash(raw)
	s.SavedLen = len(s.Items)
	s.Meta.TranscriptSHA = s.SHA
	s.Meta.TranscriptEditPending = s.EditedPending
	if good && !s.EditedPending {
		if err := writeAtomic(filepath.Join(s.dir, lastGoodFile), raw); err != nil {
			applog.Printf("last good transcript not saved: %v", err)
		}
	}
	s.saveMetaLocked()
}

func (s *Store) saveMetaLocked() {
	_ = WriteMeta(s.dir, s.Meta)
}

// accountLocked sums the usage a response carried into the meta totals. With
// no usage, the context size is estimated from the transcript's text.
func (s *Store) accountLocked(responses []*message.Message) {
	var u message.UsageDetails
	found := false
	for _, m := range responses {
		if m == nil {
			continue
		}
		for _, c := range m.Contents {
			if uc, ok := c.(*message.UsageContent); ok && uc != nil {
				u.Add(uc.Details)
				found = true
			}
		}
	}
	if found {
		s.Meta.InputTokens += u.InputTokenCount
		s.Meta.OutputTokens += u.OutputTokenCount
		s.Meta.CachedTokens += u.CachedInputTokenCount
		s.Meta.ReasoningTokens += u.ReasoningTokenCount
		if micro, ok := s.prices.CostMicros(s.Meta.Model, u.InputTokenCount, u.CachedInputTokenCount, u.OutputTokenCount); ok {
			s.Meta.CostMicros += micro
			s.Meta.CostUSD = float64(s.Meta.CostMicros) / 1e6
			s.Meta.CostKnown = true
		}
		if u.InputTokenCount > 0 {
			s.Meta.LastContextTokens = u.InputTokenCount
			return
		}
	}
	s.Meta.LastContextTokens = estimateTokens(s.Items)
}

// EstimateTextTokens estimates how many tokens a piece of text costs: ASCII
// text about four characters to a token, CJK characters about one token
// each. A Chinese sentence is not four times cheaper than an English one,
// so counting every rune as a quarter token would undercount a Chinese chat
// several times over.
func EstimateTextTokens(s string) int64 {
	if s == "" {
		return 0
	}
	ascii := 0
	tokens := 0.0
	for _, r := range s {
		if isCJK(r) {
			if ascii > 0 {
				tokens += float64(ascii) / 4
				ascii = 0
			}
			tokens++
			continue
		}
		ascii++
	}
	if ascii > 0 {
		tokens += float64(ascii) / 4
	}
	if tokens < 1 {
		return 1
	}
	return int64(math.Ceil(tokens))
}

// isCJK reports whether r is a CJK character (Han, kana, Hangul, CJK
// punctuation or fullwidth forms) that costs about one token each.
func isCJK(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x9FFF:
		return true
	case r >= 0xAC00 && r <= 0xD7AF:
		return true
	case r >= 0xF900 && r <= 0xFAFF:
		return true
	case r >= 0xFE30 && r <= 0xFE4F:
		return true
	case r >= 0xFF00 && r <= 0xFFEF:
		return true
	case r >= 0x20000 && r <= 0x2FA1F:
		return true
	}
	return false
}

// EstimateTokens is a rough size for a list of messages: CJK characters count
// about one token each, other text about four characters to a token, plus a
// little per message.
func EstimateTokens(items []*message.Message) int64 { return estimateTokens(items) }

// estimateTokens is a rough size for the context when the service reported no
// usage: weighted text tokens plus a little per message.
func estimateTokens(items []*message.Message) int64 {
	var tokens int64
	for _, m := range items {
		if m == nil {
			continue
		}
		for _, c := range m.Contents {
			switch v := c.(type) {
			case *message.TextContent:
				if v != nil {
					tokens += EstimateTextTokens(v.Text)
				}
			case *message.FunctionCallContent:
				if v != nil {
					tokens += EstimateTextTokens(v.Name) + EstimateTextTokens(v.Arguments)
				}
			case *message.FunctionResultContent:
				if v != nil {
					if s, ok := v.Result.(string); ok {
						tokens += EstimateTextTokens(s)
					}
				}
			}
		}
		tokens += 4
	}
	if tokens == 0 && len(items) > 0 {
		tokens = 1
	}
	return tokens
}

// withoutUsage drops UsageContent from messages: usage is accounted in meta,
// not kept in the transcript.
func withoutUsage(msgs []*message.Message) []*message.Message {
	out := make([]*message.Message, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		hasUsage := false
		for _, c := range m.Contents {
			if _, ok := c.(*message.UsageContent); ok {
				hasUsage = true
				break
			}
		}
		if !hasUsage {
			out = append(out, m.Clone())
			continue
		}
		kept := make(message.Contents, 0, len(m.Contents))
		for _, c := range m.Contents {
			if _, ok := c.(*message.UsageContent); !ok {
				kept = append(kept, c)
			}
		}
		if len(kept) == 0 {
			continue
		}
		cl := m.Clone()
		cl.Contents = kept
		out = append(out, cl)
	}
	return out
}

// RootDir is where conversation directories live:
// %USERPROFILE%\.yy\sessions. A sessions folder still at the old
// <user config dir>/yy/sessions is moved over on first use.
func RootDir() (string, error) {
	return yyhome.ResolveDir("sessions")
}

// ValidSessionID reports whether id is one safe path element: non-empty, not
// "." or "..", and free of path separators and a drive colon. Storage entry
// points reject anything else so a future caller cannot escape the sessions
// folder even if an outer check is missed.
func ValidSessionID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\:`) {
		return false
	}
	clean := filepath.Clean(id)
	return clean == id && !filepath.IsAbs(clean)
}

// SessionDir is a conversation's directory under RootDir.
func SessionDir(id string) (string, error) {
	if !ValidSessionID(id) {
		return "", fmt.Errorf("invalid session id %q", id)
	}
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, id), nil
}

// Remove deletes a conversation's directory. A missing directory is fine.
func Remove(dir string) error {
	if dir == "" {
		return nil
	}
	err := os.RemoveAll(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Provider is the agent's HistoryProvider over per-session Stores. Each chat
// has its own agent.Session; Bind ties the session to the chat's Store before
// the chat runs.
type Provider struct {
	mu     sync.Mutex
	stores map[*agent.Session]*Store
}

// NewProvider makes an empty provider.
func NewProvider() *Provider {
	return &Provider{stores: map[*agent.Session]*Store{}}
}

// Bind ties a session to a store.
func (p *Provider) Bind(sess *agent.Session, s *Store) {
	if sess == nil || s == nil {
		return
	}
	p.mu.Lock()
	p.stores[sess] = s
	p.mu.Unlock()
}

// Unbind forgets a session's store.
func (p *Provider) Unbind(sess *agent.Session) {
	if sess == nil {
		return
	}
	p.mu.Lock()
	delete(p.stores, sess)
	p.mu.Unlock()
}

func (p *Provider) storeFor(opts []agent.Option) *Store {
	sess, ok := agent.GetOption(opts, agent.WithSession)
	if !ok || sess == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stores[sess]
}

// Invoking returns the session's history followed by the messages to send.
func (p *Provider) Invoking(ctx context.Context, in agent.InvokingContext) ([]*message.Message, error) {
	if s := p.storeFor(in.Options); s != nil {
		return s.Invoking(ctx, in)
	}
	return in.Messages, nil
}

// Invoked stores the call's messages in the session's transcript.
func (p *Provider) Invoked(ctx context.Context, in agent.InvokedContext) error {
	if s := p.storeFor(in.Options); s != nil {
		return s.Invoked(ctx, in)
	}
	return nil
}
