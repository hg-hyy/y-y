package remoteclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"yy/internal/shown"
	"yy/internal/transcript"
)

// Event is one item of a turn's stream, as the desktop publishes it.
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
	// Status events carry the turn phase and a line to show.
	Phase string `json:"phase,omitempty"`
	// Artifact events carry the file a tool wrote or edited.
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"`
	Action  string `json:"action,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Preview string `json:"preview,omitempty"`
	// Error events carry a code and whether a retry can help.
	Code      string `json:"code,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
	// Canceled marks a turn_done event for a turn that was stopped.
	Canceled bool `json:"canceled,omitempty"`
}

// Error codes carried by Event.Code.
const (
	ErrCodeRateLimit = "rate_limit"
	ErrCodeQuota     = "quota"
	ErrCodeTransient = "transient"
)

// Event types the client reacts to.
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

// ModelInfo is one configured model entry a chat can switch to.
type ModelInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Model  string `json:"model"`
	Active bool   `json:"active,omitempty"`
}

// ModelsResult is what ListModels returns.
type ModelsResult struct {
	Models  []ModelInfo `json:"models"`
	Current string      `json:"current"`
}

// TurnPage is what yy_turn returns.
type TurnPage struct {
	Events []Event `json:"events"`
	Done   bool    `json:"done"`
	Next   int     `json:"next"`
	Reset  bool    `json:"reset,omitempty"`
}

// AskResult names the chat and turn a yy_ask started. Queued is set when
// the chat was busy and the prompt waits for the running turn.
type AskResult struct {
	TurnID    string `json:"turn_id"`
	SessionID string `json:"session_id"`
	Queued    bool   `json:"queued,omitempty"`
}

// Session is one chat in the remote chat list. Preview is the newest visible
// text on one line and Failed is how many turns failed because the model
// request failed; both stay empty/zero on an older desktop whose list has
// only the first four fields.
type Session struct {
	ID      string
	Title   string
	Updated string
	Turns   string
	Preview string
	Failed  int
}

// Message is one line of a chat's transcript.
type Message struct {
	Role string
	Text string
}

// ScreenResult is one desktop capture.
type ScreenResult struct {
	PNG        []byte
	Width      int
	Height     int
	OrigWidth  int
	OrigHeight int
}

// ParseSessions reads yy_list_sessions' answer: one chat per line, fields
// separated by tabs (id, title, updated time, turn count, and on newer
// desktops the one-line preview and failed-turn count). A 4-column line from
// an older desktop parses with an empty preview and zero failures, so the
// caller hides both.
func ParseSessions(text string) []Session {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "No chats") {
		return nil
	}
	var out []Session
	for _, line := range strings.Split(text, "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		s := Session{ID: parts[0], Title: parts[1]}
		if len(parts) > 2 {
			s.Updated = parts[2]
		}
		if len(parts) > 3 {
			s.Turns = parts[3]
		}
		if len(parts) > 4 {
			s.Preview = parts[4]
		}
		if len(parts) > 5 {
			if n, err := strconv.Atoi(strings.TrimSpace(parts[5])); err == nil && n > 0 {
				s.Failed = n
			}
		}
		out = append(out, s)
	}
	return out
}

// ParseMessages reads yy_read_session's answer: lines of "role: text". A
// user message carrying the <context> block shows only what the person
// typed, without the file blocks @mentions and attachments expand into or
// yy's model-only note after them, and harness notes ("[harness] ...", the
// meter line) are skipped, as the desktop window does. An assistant
// compaction summary ("[Summary] ..." with its <compaction_archives>
// pointer) is internal context and is skipped too, and an archive block left
// in any reply is dropped.
func ParseMessages(text string) []Message {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "This chat has no text messages") {
		return nil
	}
	var raw []Message
	for _, line := range strings.Split(text, "\n") {
		i := strings.Index(line, ": ")
		if i >= 0 {
			role := line[:i]
			if role == "user" || role == "assistant" || role == "system" || role == "tool" {
				raw = append(raw, Message{Role: role, Text: line[i+2:]})
				continue
			}
		}
		if len(raw) > 0 {
			raw[len(raw)-1].Text += "\n" + line
		}
	}
	var out []Message
	for _, m := range raw {
		switch m.Role {
		case "user":
			t := strings.TrimSpace(m.Text)
			if t == "" || strings.HasPrefix(t, "[harness] ") {
				continue
			}
			t = strings.TrimSpace(stripContextBlock(t))
			t = strings.TrimSpace(transcript.StripExpandedFiles(t))
			if t == "" {
				continue
			}
			m.Text = t
		case "assistant":
			t := shown.AssistantText(m.Text)
			if t == "" {
				continue
			}
			m.Text = t
		}
		out = append(out, m)
	}
	return out
}

// stripContextBlock drops the <context> block a first message carries, so
// the bubble shows what the person typed. A block cut off by the server's
// truncation (no closing tag) is dropped up to the truncation marker, and
// one cut off entirely leaves nothing to show.
func stripContextBlock(text string) string {
	if !strings.HasPrefix(text, "<context>") {
		return text
	}
	const end = "</context>"
	if i := strings.Index(text, end); i >= 0 {
		return strings.TrimLeft(text[i+len(end):], "\r\n")
	}
	// The truncation marker is "\n…[N characters omitted]…\n"; the real
	// message follows it when it is in the kept tail.
	if i := strings.Index(text, "\n…["); i >= 0 {
		if j := strings.Index(text[i:], "…\n"); j >= 0 {
			return strings.TrimLeft(text[i+j+len("…\n"):], "\r\n")
		}
	}
	return ""
}

// ListSessions lists the chats in the remote workspace.
func (c *Client) ListSessions(ctx context.Context) ([]Session, error) {
	text, err := c.Call(ctx, "yy_list_sessions", nil)
	if err != nil {
		return nil, err
	}
	return ParseSessions(text), nil
}

// ReadSession reads the newest messages of one chat.
func (c *Client) ReadSession(ctx context.Context, id string, limit int) ([]Message, error) {
	args := map[string]any{"id": id}
	if limit > 0 {
		args["limit"] = limit
	}
	text, err := c.Call(ctx, "yy_read_session", args)
	if err != nil {
		return nil, err
	}
	return ParseMessages(text), nil
}

// Ask starts a turn in the chat sessionID (or a new chat when empty).
func (c *Client) Ask(ctx context.Context, prompt, sessionID, clientMsgID string) (AskResult, error) {
	args := map[string]any{"prompt": prompt}
	if sessionID != "" {
		args["session_id"] = sessionID
	}
	if clientMsgID != "" {
		args["client_msg_id"] = clientMsgID
	}
	text, err := c.Call(ctx, "yy_ask", args)
	if err != nil {
		return AskResult{}, err
	}
	var out AskResult
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return AskResult{}, fmt.Errorf("yy_ask answer: %v", err)
	}
	if out.TurnID == "" {
		return AskResult{}, errors.New("yy_ask returned no turn id")
	}
	return out, nil
}

// Turn reads a turn's events after since.
func (c *Client) Turn(ctx context.Context, turnID string, since int) (TurnPage, error) {
	text, err := c.Call(ctx, "yy_turn", map[string]any{"turn_id": turnID, "since": since})
	if err != nil {
		return TurnPage{}, err
	}
	var page TurnPage
	if err := json.Unmarshal([]byte(text), &page); err != nil {
		return TurnPage{}, fmt.Errorf("yy_turn answer: %v", err)
	}
	return page, nil
}

// TurnSession reads the events of the chat's latest turn after since: the
// turn it is running, or the one waiting in the queue.
func (c *Client) TurnSession(ctx context.Context, sessionID string, since int) (TurnPage, error) {
	text, err := c.Call(ctx, "yy_turn", map[string]any{"session_id": sessionID, "since": since})
	if err != nil {
		return TurnPage{}, err
	}
	var page TurnPage
	if err := json.Unmarshal([]byte(text), &page); err != nil {
		return TurnPage{}, fmt.Errorf("yy_turn answer: %v", err)
	}
	return page, nil
}

// Approve answers a pending approval. Only the device that started the
// turn may answer; there is no remember option.
func (c *Client) Approve(ctx context.Context, approvalID string, allow bool) error {
	_, err := c.Call(ctx, "yy_approve", map[string]any{"approval_id": approvalID, "allow": allow})
	return err
}

// Answer answers a pending ask_user question.
func (c *Client) Answer(ctx context.Context, askID, answer string) error {
	_, err := c.Call(ctx, "yy_answer", map[string]any{"ask_id": askID, "answer": answer})
	return err
}

// Cancel stops the turn turnID (or the chat sessionID's latest turn when
// turnID is empty) this device started. It reports whether a running or
// queued turn was stopped; stopping a turn that already ended is not an
// error.
func (c *Client) Cancel(ctx context.Context, turnID, sessionID string) (bool, error) {
	args := map[string]any{}
	if turnID != "" {
		args["turn_id"] = turnID
	}
	if sessionID != "" {
		args["session_id"] = sessionID
	}
	text, err := c.Call(ctx, "yy_cancel", args)
	if err != nil {
		return false, err
	}
	var out struct {
		OK       bool `json:"ok"`
		Canceled bool `json:"canceled"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return false, fmt.Errorf("yy_cancel answer: %v", err)
	}
	return out.Canceled, nil
}

// Screen captures the desktop (needs the desktop scope on this device).
func (c *Client) Screen(ctx context.Context) (ScreenResult, error) {
	text, err := c.Call(ctx, "yy_screen", map[string]any{})
	if err != nil {
		return ScreenResult{}, err
	}
	var out struct {
		PNG        string `json:"png_base64"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		OrigWidth  int    `json:"orig_width"`
		OrigHeight int    `json:"orig_height"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return ScreenResult{}, fmt.Errorf("yy_screen answer: %v", err)
	}
	png, err := base64.StdEncoding.DecodeString(out.PNG)
	if err != nil {
		return ScreenResult{}, err
	}
	res := ScreenResult{PNG: png, Width: out.Width, Height: out.Height, OrigWidth: out.OrigWidth, OrigHeight: out.OrigHeight}
	if res.OrigWidth <= 0 {
		res.OrigWidth = res.Width
	}
	if res.OrigHeight <= 0 {
		res.OrigHeight = res.Height
	}
	return res, nil
}

// ListModels lists the desktop's configured models and the entry the chat
// sessionID (or a new chat when empty) talks to now.
func (c *Client) ListModels(ctx context.Context, sessionID string) (ModelsResult, error) {
	args := map[string]any{}
	if sessionID != "" {
		args["session_id"] = sessionID
	}
	text, err := c.Call(ctx, "yy_llm_list", args)
	if err != nil {
		return ModelsResult{}, err
	}
	var out ModelsResult
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return ModelsResult{}, fmt.Errorf("yy_llm_list answer: %v", err)
	}
	return out, nil
}

// PickModel switches the chat sessionID (or the default for new chats when
// empty) to the configured entry modelID and returns the desktop's label
// for it.
func (c *Client) PickModel(ctx context.Context, sessionID, modelID string) (string, error) {
	args := map[string]any{"model_id": modelID}
	if sessionID != "" {
		args["session_id"] = sessionID
	}
	text, err := c.Call(ctx, "yy_llm_pick", args)
	if err != nil {
		return "", err
	}
	var out struct {
		OK      bool   `json:"ok"`
		Current string `json:"current"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return "", fmt.Errorf("yy_llm_pick answer: %v", err)
	}
	return out.Current, nil
}

// FormatTurns renders a turn count from yy_list_sessions' "N turns" field.
func FormatTurns(turns string) string {
	if turns == "" {
		return ""
	}
	if n, err := strconv.Atoi(strings.Fields(turns)[0]); err == nil && n == 1 {
		return "1 turn"
	}
	return turns
}
