package orchestrator

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// State is where a task sits in the execution state machine.
type State string

// Task states: Created -> Queued -> Assigned -> Running, with waits for an
// approval or a tool, a retry edge back to Running, the terminal Completed /
// Failed / Canceled, and the compensation states a completed task enters
// when a saga unwinds.
const (
	StateCreated            State = "created"
	StateQueued             State = "queued"
	StateAssigned           State = "assigned"
	StateRunning            State = "running"
	StateWaitingApproval    State = "waiting_approval"
	StateWaitingTool        State = "waiting_tool"
	StateRetrying           State = "retrying"
	StateCompleted          State = "completed"
	StateFailed             State = "failed"
	StateCanceled           State = "canceled"
	StateCompensating       State = "compensating"
	StateCompensated        State = "compensated"
	StateCompensationFailed State = "compensation_failed"
)

// transitions is the state machine's edge table. Every change on the board
// must follow one of these edges, so a task can never jump from Created to
// Completed or leave a terminal state except into compensation.
var transitions = map[State][]State{
	StateCreated:            {StateQueued, StateCanceled},
	StateQueued:             {StateAssigned, StateCanceled},
	StateAssigned:           {StateRunning, StateCanceled},
	StateRunning:            {StateWaitingApproval, StateWaitingTool, StateRetrying, StateCompleted, StateFailed, StateCanceled},
	StateWaitingApproval:    {StateRunning, StateFailed, StateCanceled},
	StateWaitingTool:        {StateRunning, StateFailed, StateCanceled},
	StateRetrying:           {StateAssigned, StateFailed, StateCanceled},
	StateCompleted:          {StateCompensating},
	StateFailed:             {},
	StateCanceled:           {},
	StateCompensating:       {StateCompensated, StateCompensationFailed},
	StateCompensated:        {},
	StateCompensationFailed: {},
}

// CanTransition reports whether the state machine allows from -> to.
func CanTransition(from, to State) bool {
	for _, next := range transitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// Terminal reports whether the state is an end state of the machine (a
// completed task may still enter compensation, which is its own small
// machine).
func (s State) Terminal() bool {
	switch s {
	case StateCompleted, StateFailed, StateCanceled, StateCompensated, StateCompensationFailed:
		return true
	}
	return false
}

// Event is one recorded state change on the board: who moved from where to
// where, when, and why. It is the audit trail and the replay log of a plan.
type Event struct {
	At     string `json:"at"`
	TaskID string `json:"task_id,omitempty"`
	From   State  `json:"from,omitempty"`
	To     State  `json:"to,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// TaskEntry is one task's row on the shared task board: its contract, its
// state and version, the attempt in flight, the result it produced and the
// compensation outcome.
type TaskEntry struct {
	TaskID       string          `json:"task_id"`
	Parent       string          `json:"parent,omitempty"`
	Role         string          `json:"role,omitempty"`
	Objective    string          `json:"objective,omitempty"`
	State        State           `json:"state"`
	Attempt      int             `json:"attempt,omitempty"`
	Version      int             `json:"version"`
	Worker       string          `json:"worker,omitempty"`
	OutputSchema string          `json:"output_schema,omitempty"`
	Output       string          `json:"output,omitempty"`
	OutputValid  bool            `json:"output_valid,omitempty"`
	Error        string          `json:"error,omitempty"`
	Usage        Usage           `json:"usage,omitempty"`
	ToolCalls    int             `json:"tool_calls,omitempty"`
	Evidence     []string        `json:"evidence,omitempty"`
	Envelope     json.RawMessage `json:"envelope,omitempty"`
	Compensation string          `json:"compensation,omitempty"`
	StartedAt    string          `json:"started_at,omitempty"`
	EndedAt      string          `json:"ended_at,omitempty"`
}

// clone returns a deep copy so a reader never shares slices with the board.
func (e TaskEntry) clone() TaskEntry {
	e.Evidence = append([]string(nil), e.Evidence...)
	e.Envelope = append(json.RawMessage(nil), e.Envelope...)
	return e
}

// ErrVersionConflict is returned by Update when the entry changed since the
// caller read it (optimistic concurrency on the shared task board).
var ErrVersionConflict = errors.New("orchestrator: task entry version conflict")

// ErrNotFound is returned for an unknown task id.
var ErrNotFound = errors.New("orchestrator: task not found")

// ErrInvalidTransition is returned when a state change is not an edge of the
// state machine.
var ErrInvalidTransition = errors.New("orchestrator: invalid state transition")

// Board is the shared task table: the single authoritative place where a
// plan's tasks, their states, versions, results, events and messages live.
// Every goroutine of a run reads and writes it under its lock.
type Board struct {
	mu       sync.Mutex
	order    []string
	tasks    map[string]*TaskEntry
	events   []Event
	messages []Message
	msgIndex map[string]int
	dead     []Message
	seq      int
	now      func() time.Time
}

// NewBoard validates the plan and seeds one Created entry per task.
func NewBoard(plan Plan, now func() time.Time) (*Board, error) {
	if err := plan.Validate(); err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	b := &Board{
		tasks:    make(map[string]*TaskEntry, len(plan.Tasks)),
		msgIndex: map[string]int{},
		now:      now,
	}
	for _, t := range plan.Tasks {
		b.order = append(b.order, t.ID)
		b.tasks[t.ID] = &TaskEntry{
			TaskID:       t.ID,
			Parent:       t.Parent,
			Role:         t.Role,
			Objective:    t.Objective,
			OutputSchema: t.OutputSchema,
			State:        StateCreated,
		}
	}
	return b, nil
}

// Get returns a copy of one task entry.
func (b *Board) Get(id string) (TaskEntry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.tasks[id]
	if !ok {
		return TaskEntry{}, false
	}
	return e.clone(), true
}

// Snapshot returns copies of every entry in plan order.
func (b *Board) Snapshot() []TaskEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]TaskEntry, 0, len(b.order))
	for _, id := range b.order {
		out = append(out, b.tasks[id].clone())
	}
	return out
}

// Events returns a copy of the recorded state changes.
func (b *Board) Events() []Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Event(nil), b.events...)
}

// stamp returns the board's clock as an RFC 3339 UTC string.
func (b *Board) stamp() string {
	return b.now().UTC().Format(time.RFC3339Nano)
}

// transitionLocked applies one state machine edge and records its event.
func (b *Board) transitionLocked(e *TaskEntry, to State, detail string) error {
	if e.State == to {
		return fmt.Errorf("%w: task %s is already %s", ErrInvalidTransition, e.TaskID, to)
	}
	if !CanTransition(e.State, to) {
		return fmt.Errorf("%w: task %s %s -> %s", ErrInvalidTransition, e.TaskID, e.State, to)
	}
	from := e.State
	e.State = to
	e.Version++
	now := b.stamp()
	if to == StateRunning && e.StartedAt == "" {
		e.StartedAt = now
	}
	switch to {
	case StateCompleted, StateFailed, StateCanceled, StateCompensated, StateCompensationFailed:
		e.EndedAt = now
	}
	b.events = append(b.events, Event{At: now, TaskID: e.TaskID, From: from, To: to, Detail: detail})
	return nil
}

// Transition moves one task along a state machine edge.
func (b *Board) Transition(id string, to State, detail string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.tasks[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return b.transitionLocked(e, to, detail)
}

// Update changes one entry under optimistic concurrency: the caller passes
// the version it read, the change runs on a copy, and the write is refused
// with ErrVersionConflict when another writer moved the entry first.
func (b *Board) Update(id string, expectedVersion int, fn func(*TaskEntry) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.tasks[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if e.Version != expectedVersion {
		return fmt.Errorf("%w: task %s is at version %d, caller expected %d", ErrVersionConflict, id, e.Version, expectedVersion)
	}
	cp := e.clone()
	if err := fn(&cp); err != nil {
		return err
	}
	cp.Version++
	*e = cp
	return nil
}

// SeedCompleted copies the tasks a previous run of the same plan finished
// onto the board, so a resumed run keeps their results instead of running
// them again. Only entries of this plan in the Completed state are taken;
// anything else starts fresh. It returns the ids that were seeded.
func (b *Board) SeedCompleted(prior []TaskEntry) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var seeded []string
	for _, p := range prior {
		e, ok := b.tasks[p.TaskID]
		if !ok || p.State != StateCompleted || e.State != StateCreated {
			continue
		}
		cp := p.clone()
		cp.Version = e.Version + 1
		cp.Compensation = ""
		*e = cp
		b.events = append(b.events, Event{
			At: b.stamp(), TaskID: e.TaskID, From: StateCreated, To: StateCompleted,
			Detail: "resumed: completed in an earlier run",
		})
		seeded = append(seeded, e.TaskID)
	}
	return seeded
}

// Message schema and limits: a message is a row on the shared task board,
// not a bus. It carries an id (dedupe), a sender and a recipient task (or
// "*"), a type, a correlation id, the schema version, a payload reference,
// and a time to live.
const (
	// CurrentSchemaVersion is the only message schema this build accepts.
	CurrentSchemaVersion = 1
	// MaxMessageTTLMS is the longest time to live a message may ask for
	// (one hour); a longer request is refused.
	MaxMessageTTLMS = int64(time.Hour / time.Millisecond)
	// MaxPayloadRefRunes bounds the payload reference length.
	MaxPayloadRefRunes = 512
)

// Message errors.
var (
	ErrDuplicateMessage   = errors.New("orchestrator: duplicate message")
	ErrSchemaVersion      = errors.New("orchestrator: unsupported message schema version")
	ErrMessageExpired     = errors.New("orchestrator: message ttl expired")
	ErrMessageLoop        = errors.New("orchestrator: message would loop back to its sender")
	ErrUnknownRecipient   = errors.New("orchestrator: unknown message recipient")
	ErrTTLTooLong         = errors.New("orchestrator: message ttl over the limit")
	ErrPayloadMissing     = errors.New("orchestrator: result message has no payload reference")
	ErrMessageIncomplete  = errors.New("orchestrator: message is missing a required field")
	ErrPayloadTooLong     = errors.New("orchestrator: message payload reference is too long")
	ErrUnknownMessageType = errors.New("orchestrator: unknown message type")
)

// Known message types.
const (
	MsgNote   = "note"
	MsgResult = "result"
	MsgError  = "error"
	MsgAsk    = "ask"
)

var knownMessageTypes = map[string]bool{MsgNote: true, MsgResult: true, MsgError: true, MsgAsk: true}

// Message is one message row on the shared task board.
type Message struct {
	ID            string `json:"id"`
	From          string `json:"from"`
	To            string `json:"to"`
	Type          string `json:"type"`
	CorrelationID string `json:"correlation_id,omitempty"`
	SchemaVersion int    `json:"schema_version"`
	PayloadRef    string `json:"payload_ref,omitempty"`
	TTLMS         int64  `json:"ttl_ms,omitempty"`
	At            string `json:"at,omitempty"`
	Seq           int    `json:"seq,omitempty"`
	Acked         bool   `json:"acked,omitempty"`
}

// expired reports whether the message's time to live ran out at now.
func (m Message) expired(now time.Time) bool {
	if m.TTLMS <= 0 || m.At == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, m.At)
	if err != nil {
		return false
	}
	return !now.Before(at.Add(time.Duration(m.TTLMS) * time.Millisecond))
}

// deadLetter records a message that cannot be delivered and returns why.
func (b *Board) deadLetter(m Message, reason error) error {
	m.Acked = false
	b.dead = append(b.dead, m)
	b.events = append(b.events, Event{At: b.stamp(), TaskID: m.From, Detail: "message " + m.ID + " dead-lettered: " + reason.Error()})
	return reason
}

// Post puts one message on the board. It returns (false, nil) for a message
// whose id was already posted (dedupe, so an at-least-once sender can post
// twice safely). A message with a bad schema version, an unknown type or
// recipient, a loop back to its sender, a missing or oversized payload
// reference, or an expired or over-long TTL is dead-lettered and the reason
// returned.
func (b *Board) Post(m Message) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if m.ID == "" || m.From == "" || m.To == "" || m.Type == "" {
		return false, b.deadLetter(m, ErrMessageIncomplete)
	}
	if m.SchemaVersion != CurrentSchemaVersion {
		return false, b.deadLetter(m, ErrSchemaVersion)
	}
	if !knownMessageTypes[m.Type] {
		return false, b.deadLetter(m, ErrUnknownMessageType)
	}
	if _, dup := b.msgIndex[m.ID]; dup {
		return false, nil
	}
	if m.From == m.To {
		return false, b.deadLetter(m, ErrMessageLoop)
	}
	if m.To != "*" {
		if _, ok := b.tasks[m.To]; !ok {
			return false, b.deadLetter(m, ErrUnknownRecipient)
		}
	}
	if m.TTLMS < 0 || m.TTLMS > MaxMessageTTLMS {
		return false, b.deadLetter(m, ErrTTLTooLong)
	}
	if len([]rune(m.PayloadRef)) > MaxPayloadRefRunes {
		return false, b.deadLetter(m, ErrPayloadTooLong)
	}
	if m.Type == MsgResult && m.PayloadRef == "" {
		return false, b.deadLetter(m, ErrPayloadMissing)
	}
	if m.At == "" {
		m.At = now.UTC().Format(time.RFC3339Nano)
	} else if m.expired(now) {
		return false, b.deadLetter(m, ErrMessageExpired)
	}
	if m.TTLMS > 0 && m.expired(now) {
		return false, b.deadLetter(m, ErrMessageExpired)
	}
	b.seq++
	m.Seq = b.seq
	b.msgIndex[m.ID] = len(b.messages)
	b.messages = append(b.messages, m)
	b.events = append(b.events, Event{At: m.At, TaskID: m.From, Detail: "message " + m.ID + " (" + m.Type + ")"})
	return true, nil
}

// Ack marks a message as acknowledged. An unacked message stays in its
// recipient's inbox and is delivered again on the next read (at least once).
func (b *Board) Ack(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	i, ok := b.msgIndex[id]
	if !ok || b.messages[i].Acked {
		return false
	}
	b.messages[i].Acked = true
	return true
}

// Inbox returns the unacked, unexpired messages addressed to a task (or to
// "*"), oldest first. Messages of one sender keep their posting order.
func (b *Board) Inbox(taskID string) []Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	var out []Message
	for _, m := range b.messages {
		if m.Acked || (m.To != taskID && m.To != "*") {
			continue
		}
		if m.expired(now) {
			continue
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Messages returns a copy of every accepted message, including acked ones.
func (b *Board) Messages() []Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Message(nil), b.messages...)
}

// DeadLetters returns the messages that were refused.
func (b *Board) DeadLetters() []Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Message(nil), b.dead...)
}
