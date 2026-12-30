// Package remote is yy's remote-control surface (plan A: the window process
// is the host). It serves the MCP tool face, pairing, device tokens, remote
// approvals and the embedded phone page over HTTPS; the host (internal/app)
// supplies the turns, the desktop and the session store through Host.
package remote

import (
	"errors"
	"strings"
	"time"
)

// The scopes a paired device can hold, as config and the wire spell them.
const (
	ScopeRead    = "read"
	ScopeChat    = "chat"
	ScopeWrite   = "write"
	ScopeDesktop = "desktop"
)

// DefaultScopes is what a newly paired device gets: reading and chatting.
// Writing and desktop control are switched on per device on the desktop.
func DefaultScopes() []string { return []string{ScopeRead, ScopeChat} }

// ValidScope reports whether s names a scope.
func ValidScope(s string) bool {
	switch s {
	case ScopeRead, ScopeChat, ScopeWrite, ScopeDesktop:
		return true
	}
	return false
}

// NormalizeScopes keeps the known scopes, in the canonical order, without
// duplicates.
func NormalizeScopes(in []string) []string {
	has := map[string]bool{}
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if ValidScope(s) {
			has[s] = true
		}
	}
	out := make([]string, 0, len(has))
	for _, s := range []string{ScopeRead, ScopeChat, ScopeWrite, ScopeDesktop} {
		if has[s] {
			out = append(out, s)
		}
	}
	return out
}

// HasScope reports whether scopes contains want.
func HasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want {
			return true
		}
	}
	return false
}

// Device is one paired phone as devices.json keeps it. The token itself is
// never stored, only its SHA-256 hash.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Platform  string    `json:"platform,omitempty"`
	PubKey    string    `json:"pubkey"`
	TokenHash string    `json:"token_hash"`
	Scopes    []string  `json:"scopes"`
	PairedAt  time.Time `json:"paired_at"`
	LastSeen  time.Time `json:"last_seen,omitempty"`
}

// HasScope reports whether the device holds scope s.
func (d Device) HasScope(s string) bool { return HasScope(d.Scopes, s) }

// Event types carried by yy_turn and /events.
const (
	EventUser            = "user_message"
	EventText            = "text_delta"
	EventTextReset       = "text_reset"
	EventToolCall        = "tool_call"
	EventToolResult      = "tool_result"
	EventToolEnd         = "tool_end"
	EventApprovalRequest = "approval_request"
	EventApprovalAnswer  = "approval_answer"
	EventAskUser         = "ask_user_request"
	EventAskUserAnswer   = "ask_user_answer"
	EventStatus          = "status"
	EventArtifact        = "artifact"
	EventTurnDone        = "turn_done"
	EventError           = "error"
)

// Error codes carried by EventError so a client can tell a rate limit or an
// exhausted quota from a plain failure and offer the right next step.
const (
	ErrCodeRateLimit = "rate_limit"
	ErrCodeQuota     = "quota"
	ErrCodeTransient = "transient"
)

// Event is one item of a turn's stream. Only the fields that belong to Type
// are set.
type Event struct {
	Seq        int      `json:"seq"`
	Type       string   `json:"type"`
	Turn       string   `json:"turn,omitempty"`
	Text       string   `json:"text,omitempty"`
	CallID     string   `json:"call_id,omitempty"`
	Tool       string   `json:"tool,omitempty"`
	Lead       string   `json:"lead,omitempty"`
	Strong     string   `json:"strong,omitempty"`
	Tail       string   `json:"tail,omitempty"`
	ApprovalID string   `json:"approval_id,omitempty"`
	Summary    string   `json:"summary,omitempty"`
	Impact     string   `json:"impact,omitempty"`
	ExpiresIn  int      `json:"expires_in,omitempty"`
	Answer     string   `json:"answer,omitempty"`
	By         string   `json:"by,omitempty"`
	AskID      string   `json:"ask_id,omitempty"`
	Question   string   `json:"question,omitempty"`
	Options    []string `json:"options,omitempty"`
	Multi      bool     `json:"multi,omitempty"`
	Err        string   `json:"error,omitempty"`
	At         string   `json:"at,omitempty"`
	// Status events carry the phase the turn is in ("running", "thinking",
	// "tool", "retrying", "queued") and a line for the phone to show.
	Phase string `json:"phase,omitempty"`
	// Artifact events carry the file a tool wrote or edited.
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"`
	Action  string `json:"action,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Preview string `json:"preview,omitempty"`
	// Error events carry a machine-readable code (ErrCode*) and whether a
	// retry can help.
	Code      string `json:"code,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
	// Canceled marks a turn_done event published because the turn was
	// stopped (yy_cancel or the desktop stop button).
	Canceled bool `json:"canceled,omitempty"`
}

// ModelInfo is one configured model entry a chat can switch to.
type ModelInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Model  string `json:"model"`
	Active bool   `json:"active,omitempty"`
}

// ModelsResult is what yy_llm_list returns: the configured entries and the
// entry the chat (or a new chat) talks to now.
type ModelsResult struct {
	Models  []ModelInfo `json:"models"`
	Current string      `json:"current"`
}

// AskRequest is what yy_ask hands the host: a prompt for a chat in the
// remote workspace, plus the idempotency key and the turn id to publish under.
type AskRequest struct {
	Prompt      string
	SessionID   string
	ClientMsgID string
	TurnID      string
	DeviceID    string
}

// AskResult names the chat and turn a yy_ask started. Queued is set when the
// chat already had a turn running: the prompt waits for it to finish and then
// runs as the same turn id.
type AskResult struct {
	SessionID string `json:"session_id"`
	Queued    bool   `json:"queued,omitempty"`
}

// TurnPage is what yy_turn returns: the events after the cursor, whether the
// turn is done, the next cursor, and whether the buffer was trimmed past the
// cursor (reset: reload the chat from yy_read_session).
type TurnPage struct {
	Events []Event `json:"events"`
	Done   bool    `json:"done"`
	Next   int     `json:"next"`
	Reset  bool    `json:"reset,omitempty"`
}

// ApprovalRequest describes a call waiting for an answer.
type ApprovalRequest struct {
	Tool    string
	Summary string
	Impact  string
}

// QuestionRequest is a model question waiting for an answer.
type QuestionRequest struct {
	Question string
	Options  []string
	Multi    bool
}

// SessionInfo is one chat as the remote chat list shows it: its title and
// times, plus the newest visible text as a one-line preview and how many
// turns failed because the model request failed.
type SessionInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Updated     string `json:"updated,omitempty"`
	Turns       int    `json:"turns,omitempty"`
	Preview     string `json:"preview,omitempty"`
	FailedTurns int    `json:"failed_turns,omitempty"`
}

// Message is one line of a chat's transcript.
type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Search limits shared by yy_search_sessions and the desktop host: the query
// (after trimming) is at most SearchMaxQueryRunes runes, and limit defaults
// to SearchDefaultLimit and is clamped to SearchMaxLimit hits.
const (
	SearchMaxQueryRunes = 120
	SearchDefaultLimit  = 50
	SearchMaxLimit      = 100
)

// SearchSpan is a rune range [Start, End) inside a hit's snippet to highlight.
type SearchSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// SearchHit is one content match in a chat: the turn it is in, whether it is
// the reply or an artifact name, the snippet around the words and the rune
// spans of the snippet to highlight.
type SearchHit struct {
	Turn     int          `json:"turn,omitempty"`
	Reply    bool         `json:"reply,omitempty"`
	Artifact bool         `json:"artifact,omitempty"`
	Archived bool         `json:"archived,omitempty"`
	Snippet  string       `json:"snippet"`
	Spans    []SearchSpan `json:"spans,omitempty"`
}

// SearchSession is one chat with content matches.
type SearchSession struct {
	ID    string      `json:"id"`
	Title string      `json:"title"`
	Hits  []SearchHit `json:"hits"`
}

// SearchResult is what yy_search_sessions returns: content matches grouped
// by chat (title matches are not included; clients filter titles locally),
// the total number of matches found and how many chats could not be read.
type SearchResult struct {
	Sessions  []SearchSession `json:"sessions,omitempty"`
	Total     int             `json:"total"`
	Skipped   int             `json:"skipped,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
}

// Usage limits shared by yy_usage and the desktop host: one call aggregates
// at most UsageMaxSessions chats updated within the last UsageMaxRangeDays
// days from the remote workspace.
const (
	UsageMaxSessions  = 200
	UsageMaxRangeDays = 90
)

// UsageResult is what yy_usage returns: real aggregated use of the chats in
// the remote workspace (or of one chat when session_id is given). CostKnown
// is false when any counted chat used a model without a price; CostMicros
// then adds only the priced chats. It never carries endpoints, keys,
// accounts or model configuration text.
type UsageResult struct {
	Sessions        int   `json:"sessions"`
	Turns           int   `json:"turns"`
	InputTokens     int64 `json:"input_tokens"`
	OutputTokens    int64 `json:"output_tokens"`
	CachedTokens    int64 `json:"cached_tokens"`
	ReasoningTokens int64 `json:"reasoning_tokens"`
	CostMicros      int64 `json:"cost_micros"`
	CostKnown       bool  `json:"cost_known"`
	ElapsedMS       int64 `json:"elapsed_ms"`
	Truncated       bool  `json:"truncated,omitempty"`
}

// Workspace read-only view limits shared by yy_ws_tree/yy_ws_git and the
// desktop host: a tree call returns at most WSTreeMaxEntries entries down to
// WSTreeMaxDepth levels below the requested folder.
const (
	WSTreeMaxDepth   = 4
	WSTreeMaxEntries = 400
)

// WSTreeEntry is one file or folder of the read-only workspace tree. Path is
// relative to the workspace root with forward slashes; sensitive files and
// .git internals never appear.
type WSTreeEntry struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir,omitempty"`
}

// WSTreeResult is what yy_ws_tree returns: the entries below the requested
// folder (depth-first, sorted), how deep the walk went, whether the depth or
// entry limit cut the tree and the folder path relative to the workspace root
// ("" for the root).
type WSTreeResult struct {
	Path      string        `json:"path,omitempty"`
	Entries   []WSTreeEntry `json:"entries,omitempty"`
	Depth     int           `json:"depth,omitempty"`
	Truncated bool          `json:"truncated,omitempty"`
}

// WSGitResult is what yy_ws_git returns: the current branch, how many files
// are dirty, ahead/behind counts (0 when there is no upstream) and the
// newest commit summary. IsRepo is false when the workspace is not a git
// repository (a normal empty state, not an error).
type WSGitResult struct {
	IsRepo   bool   `json:"is_repo"`
	Branch   string `json:"branch,omitempty"`
	Dirty    int    `json:"dirty,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Subject  string `json:"subject,omitempty"`
	At       string `json:"at,omitempty"`
	Detached bool   `json:"detached,omitempty"`
	Upstream bool   `json:"upstream,omitempty"`
}

// ScreenResult is one desktop capture. Width and Height are the size of the
// PNG (which may be scaled down to stay under the size limit); OrigWidth and
// OrigHeight are the desktop's pixel size, so a point in the image maps to a
// screen pixel by multiplying by OrigWidth/Width and OrigHeight/Height.
type ScreenResult struct {
	PNG        []byte
	Width      int
	Height     int
	OrigWidth  int
	OrigHeight int
}

// Errors the server answers with.
var (
	ErrTLSRequired  = errors.New("a non-loopback listen address needs TLS: set a certificate and key")
	ErrBadListen    = errors.New("listen address must be host:port")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrReplay       = errors.New("replayed or expired request")
	ErrPairLocked   = errors.New("too many wrong codes: pairing is locked for a while")
	ErrPairExpired  = errors.New("the pairing code expired or was already used")
	ErrPairBadCode  = errors.New("wrong pairing code")
	ErrPairBusy     = errors.New("another pairing is in progress")
	ErrDeviceLimit  = errors.New("too many paired devices")
	ErrBusy         = errors.New("this chat already has a turn running and one queued")
	ErrBadSignature = errors.New("bad pairing signature")
)
