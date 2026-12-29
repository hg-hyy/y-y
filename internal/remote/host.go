package remote

import (
	"context"
	"sync"
	"time"
)

// TurnIO is what the host uses while running a remote turn: publishing
// events to the phone and asking for approval or an answer. The server
// implements it; the host gets one per yy_ask.
type TurnIO interface {
	// Publish appends an event to the turn's stream (text, tool calls, ...).
	// The server stamps Seq, Turn and the turn_done state.
	Publish(ev Event)
	// AskApproval blocks until the phone answers, the desktop answers
	// (CloseApproval), the turn is cancelled or the timeout passes.
	AskApproval(ctx context.Context, req ApprovalRequest) (allow, answered bool)
	// CloseApproval resolves the pending approval with the desktop's answer.
	CloseApproval(allow bool, by string)
	// AskQuestion blocks until the phone or desktop answers a question.
	AskQuestion(ctx context.Context, req QuestionRequest) (answer string, answered bool)
	// CloseQuestion resolves the pending question with the desktop's answer.
	CloseQuestion(answer, by string)
	// Timeout is the configured approval timeout (0 waits forever).
	Timeout() time.Duration
	// TurnID is the turn's id in the event stream.
	TurnID() string
}

// Publisher is the event-only face of a turn. A turn started on the desktop
// in a chat the phone follows publishes through one, so the phone sees its
// status, text, tools and artifacts without routing approvals or questions
// to it.
type Publisher interface {
	Publish(ev Event)
}

// Host is what internal/app implements for the remote server: starting a
// turn in the remote workspace, listing chats, reading a transcript and
// capturing the desktop. The server owns pairing, devices, events, approvals
// and the MCP tool face.
type Host interface {
	// Ask starts a turn in the chat req.SessionID (or a new chat when
	// empty) inside the remote workspace and returns once the chat exists;
	// the turn itself runs in the background and publishes its events
	// through io, ending with turn_done.
	Ask(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error)
	// Sessions lists the chats in the remote workspace.
	Sessions(ctx context.Context) ([]SessionInfo, error)
	// Transcript returns the messages of one chat in the remote workspace.
	Transcript(ctx context.Context, sessionID string) ([]Message, error)
	// Screen captures the desktop for yy_screen (scope desktop).
	Screen(ctx context.Context) (ScreenResult, error)
	// Models lists the configured model entries and the entry the chat
	// sessionID (or a new chat when empty) talks to now.
	Models(ctx context.Context, sessionID string) (ModelsResult, error)
	// PickModel makes the chat sessionID (or the default for new chats when
	// empty) talk to the configured entry modelID and returns its label.
	// It only chooses among configured models: it never changes the
	// approval mode, the sandbox or trust.
	PickModel(ctx context.Context, sessionID, modelID string) (string, error)
	// Cancel stops the remote turn turnID (started through Ask) and reports
	// whether a running or queued turn was stopped. Stopping a finished or
	// already stopped turn is not an error (it returns false).
	Cancel(ctx context.Context, turnID string) (bool, error)
	// SearchSessions scans the text of chats in the remote workspace for
	// query (user messages, replies, artifact names and archived turns,
	// read-only and with no index) and returns content matches grouped by
	// chat, at most limit hits. Side chats and chats outside the remote
	// workspace are never searched; title matches are left to the clients.
	SearchSessions(ctx context.Context, query string, limit int) (SearchResult, error)
	// Usage aggregates the real token, cost and elapsed use of chats in the
	// remote workspace (or of one chat when sessionID is not empty). Side
	// chats and chats outside the remote workspace are not counted;
	// CostKnown is false when any counted chat used an unpriced model.
	Usage(ctx context.Context, sessionID string) (UsageResult, error)
	// WSTree lists the files and folders below the folder path (relative to
	// the remote workspace root, "" for the root) down to depth levels.
	// Sensitive files and .git internals never appear, symlinks are not
	// followed and every path must resolve inside the workspace root.
	WSTree(ctx context.Context, path string, depth int) (WSTreeResult, error)
	// WSGit returns the read-only git summary of the remote workspace
	// (branch, dirty count, ahead/behind and the newest commit). A folder
	// that is not a git repository answers IsRepo false, not an error.
	WSGit(ctx context.Context) (WSGitResult, error)
}

// turnIO binds one turn and its requesting device to the server.
type turnIO struct {
	s          *Server
	turn       string
	device     string
	mu         sync.Mutex
	approvalID string
	askID      string
}

func (t *turnIO) Publish(ev Event) { t.s.hub.publish(t.turn, ev) }

func (t *turnIO) TurnID() string { return t.turn }

// localTurn publishes events for a turn started on the desktop in a chat.
type localTurn struct {
	s    *Server
	turn string
}

func (t *localTurn) Publish(ev Event) { t.s.hub.publish(t.turn, ev) }

// LocalTurn registers a locally started turn in session and returns its
// publisher. Phones following the chat replay the running turn and receive
// the events published through it; approvals and questions stay on the
// desktop. It returns nil when session is empty.
func (s *Server) LocalTurn(session string) Publisher {
	if session == "" {
		return nil
	}
	turn := "local_" + randomHex(6)
	s.hub.ensure(turn)
	s.hub.bind(turn, session)
	return &localTurn{s: s, turn: turn}
}

type turnIOKey struct{}

// WithTurnIO ties ctx to the turn io of a remote turn: app's approval and
// question entry points find it there.
func WithTurnIO(ctx context.Context, io TurnIO) context.Context {
	return context.WithValue(ctx, turnIOKey{}, io)
}

// TurnIOFrom returns the remote turn io carried by ctx, or nil for a local
// turn.
func TurnIOFrom(ctx context.Context) TurnIO {
	io, _ := ctx.Value(turnIOKey{}).(TurnIO)
	return io
}
