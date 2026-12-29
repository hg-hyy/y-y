package remote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	yymcp "yy/internal/mcp"
)

// toolEntry caches the MCP server built for one device and scope set.
type toolEntry struct {
	sig string
	srv *mcp.Server
}

type mcpDeviceKey struct{}

// toolServerFor returns the MCP server for dev: the workspace tools its
// scopes allow plus the chat/desktop tools. The cache is keyed by device and
// scopes, so changing a device's scopes gives its next session a new tool
// list; every handler also re-checks the live scopes on each call.
func (s *Server) toolServerFor(dev Device) *mcp.Server {
	sig := dev.ID + "|" + strings.Join(NormalizeScopes(dev.Scopes), ",")
	s.mu.Lock()
	if e, ok := s.tools[dev.ID]; ok && e.sig == sig {
		srv := e.srv
		s.mu.Unlock()
		return srv
	}
	s.mu.Unlock()
	deviceID := dev.ID
	allow := func(name string) bool { return s.toolAllowed(s.liveScopes(deviceID), name) }
	srv := yymcp.NewRemoteToolServer(s.opts.Workspace, allow, func(ctx context.Context, command string, timeoutS int) (string, error) {
		return s.runRemoteBash(ctx, deviceID, command, timeoutS)
	})
	s.addRemoteTools(srv, dev.ID, allow)
	s.mu.Lock()
	s.tools[dev.ID] = &toolEntry{sig: sig, srv: srv}
	s.mu.Unlock()
	return srv
}

// toolAllowed reports whether scopes permit tool name, using the single
// ToolScopes table.
func (s *Server) toolAllowed(scopes []string, name string) bool {
	sc, ok := ToolScopes()[name]
	if !ok {
		return false
	}
	return HasScope(scopes, sc)
}

func (s *Server) liveScopes(deviceID string) []string {
	if d, ok := s.devices.get(deviceID); ok {
		return d.Scopes
	}
	return nil
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func errResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// addRemoteTools registers the remote-only tools on srv, each gated by scope.
func (s *Server) addRemoteTools(srv *mcp.Server, deviceID string, allow func(string) bool) {
	add := func(name, desc string, props map[string]any, fn func(context.Context, json.RawMessage, []string) (string, error)) {
		if !allow(name) {
			return
		}
		if props == nil {
			props = map[string]any{}
		}
		srv.AddTool(&mcp.Tool{
			Name:        name,
			Description: desc,
			InputSchema: map[string]any{"type": "object", "properties": props},
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			scopes := s.liveScopes(deviceID)
			if !s.toolAllowed(scopes, name) {
				s.audit("remote.call", "device "+deviceID+" "+name+" refused (scope)")
				return errResult(ErrForbidden), nil
			}
			s.audit("remote.call", "device "+deviceID+" "+name)
			out, err := fn(ctx, req.Params.Arguments, scopes)
			if err != nil {
				return errResult(err), nil
			}
			return textResult(out), nil
		})
	}

	add("yy_ask", "Start a turn in the remote workspace: {prompt, session_id?, client_msg_id?} returns {turn_id, session_id}; poll yy_turn for events.",
		map[string]any{
			"prompt":        map[string]any{"type": "string"},
			"session_id":    map[string]any{"type": "string"},
			"client_msg_id": map[string]any{"type": "string"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				Prompt      string `json:"prompt"`
				SessionID   string `json:"session_id"`
				ClientMsgID string `json:"client_msg_id"`
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", fmt.Errorf("bad arguments: %w", err)
			}
			if strings.TrimSpace(in.Prompt) == "" {
				return "", errors.New("prompt is required")
			}
			if len(in.Prompt) > 100000 {
				return "", errors.New("prompt is too long")
			}
			return s.toolAsk(ctx, deviceID, in.Prompt, in.SessionID, in.ClientMsgID)
		})

	add("yy_turn", "Read a turn's events after a cursor: {turn_id or session_id, since?} returns {events, done, next, reset?}. With session_id it follows the chat's latest turn (read-only for a device that did not start it).",
		map[string]any{
			"turn_id":    map[string]any{"type": "string"},
			"session_id": map[string]any{"type": "string"},
			"since":      map[string]any{"type": "integer"},
		}, func(_ context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				TurnID    string `json:"turn_id"`
				SessionID string `json:"session_id"`
				Since     int    `json:"since"`
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", fmt.Errorf("bad arguments: %w", err)
			}
			turnID := in.TurnID
			if turnID == "" && in.SessionID != "" {
				latest, ok := s.hub.latestTurn(in.SessionID)
				if !ok {
					out, _ := json.Marshal(TurnPage{Next: in.Since})
					return string(out), nil
				}
				turnID = latest
			}
			page, ok := s.hub.page(turnID, in.Since)
			if !ok {
				return "", errors.New("unknown turn")
			}
			out, _ := json.Marshal(page)
			return string(out), nil
		})

	add("yy_approve", "Answer a pending approval: {approval_id, allow}. Only the device that started the turn may answer.",
		map[string]any{
			"approval_id": map[string]any{"type": "string"},
			"allow":       map[string]any{"type": "boolean"},
		}, func(_ context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				ApprovalID string `json:"approval_id"`
				Allow      bool   `json:"allow"`
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", fmt.Errorf("bad arguments: %w", err)
			}
			if err := s.resolveApproval(in.ApprovalID, in.Allow, "", deviceID); err != nil {
				return "", err
			}
			return `{"ok":true}`, nil
		})

	add("yy_answer", "Answer a pending ask_user question: {ask_id, answer}. Only the device that started the turn may answer.",
		map[string]any{
			"ask_id": map[string]any{"type": "string"},
			"answer": map[string]any{"type": "string"},
		}, func(_ context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				AskID  string `json:"ask_id"`
				Answer string `json:"answer"`
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", fmt.Errorf("bad arguments: %w", err)
			}
			if err := s.resolveQuestion(in.AskID, in.Answer, "", deviceID); err != nil {
				return "", err
			}
			return `{"ok":true}`, nil
		})

	add("yy_cancel", "Stop the turn this device started: {turn_id? or session_id?} returns {ok, canceled}. Only the device that started the turn may stop it; stopping a finished turn is not an error.",
		map[string]any{
			"turn_id":    map[string]any{"type": "string"},
			"session_id": map[string]any{"type": "string"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				TurnID    string `json:"turn_id"`
				SessionID string `json:"session_id"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			return s.toolCancel(ctx, deviceID, strings.TrimSpace(in.TurnID), strings.TrimSpace(in.SessionID))
		})

	add("yy_search_sessions", "Search the text of chats in the remote workspace: {query, limit?} returns {sessions:[{id,title,hits:[{turn,reply,artifact,archived,snippet,spans}]}], total, skipped?, truncated?}. Read-only: title matches are filtered by the client, side chats and chats outside the remote workspace are never searched, and nothing is indexed or written.",
		map[string]any{
			"query": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			q := strings.TrimSpace(in.Query)
			if q == "" {
				return "", errors.New("query is required")
			}
			if utf8.RuneCountInString(q) > SearchMaxQueryRunes {
				return "", errors.New("query is too long")
			}
			limit := in.Limit
			if limit <= 0 {
				limit = SearchDefaultLimit
			}
			if limit > SearchMaxLimit {
				limit = SearchMaxLimit
			}
			res, err := s.opts.Host.SearchSessions(ctx, q, limit)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		})

	add("yy_usage", "Aggregate real token and cost usage of chats in the remote workspace: {session_id?} returns {sessions, turns, input_tokens, output_tokens, cached_tokens, reasoning_tokens, cost_micros, cost_known, elapsed_ms, truncated?}. Read-only: side chats and chats outside the remote workspace are not counted; chats older than 90 days and beyond 200 chats are left out (truncated). cost_known is false when a model has no price and cost_micros then adds only priced chats. Never returns endpoints, keys, accounts or model configuration.",
		map[string]any{
			"session_id": map[string]any{"type": "string"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			var in struct {
				SessionID string `json:"session_id"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			res, err := s.opts.Host.Usage(ctx, strings.TrimSpace(in.SessionID))
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		})

	add("yy_ws_tree", "List the read-only file tree of the remote workspace: {path?, depth?} returns {path?, entries:[{path, dir?}], depth?, truncated?}. path is relative to the workspace root (default the root); depth defaults to 1 and is clamped to 1..4; at most 400 entries are returned. Sensitive files (.env*, keys, credentials), .git internals and anything outside the workspace root never appear; symlinks are not followed.",
		map[string]any{
			"path":  map[string]any{"type": "string"},
			"depth": map[string]any{"type": "integer"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			var in struct {
				Path  string `json:"path"`
				Depth int    `json:"depth"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			depth := in.Depth
			if depth <= 0 {
				depth = 1
			}
			if depth > WSTreeMaxDepth {
				depth = WSTreeMaxDepth
			}
			res, err := s.opts.Host.WSTree(ctx, strings.TrimSpace(in.Path), depth)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		})

	add("yy_ws_git", "Read the git summary of the remote workspace: {} returns {is_repo, branch, dirty, ahead, behind, commit, subject, at, detached?, upstream?}. Read-only (rev-parse, status --porcelain, log -1); a folder that is not a git repository answers is_repo false instead of an error.",
		nil, func(ctx context.Context, _ json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			res, err := s.opts.Host.WSGit(ctx)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		})

	add("yy_screen", "Capture the desktop (scope desktop): {max_width?} returns {png_base64, width, height, orig_width, orig_height} (PNG at most 200 KB; a point in the image maps to a screen pixel by multiplying by orig_width/width and orig_height/height).",
		map[string]any{
			"max_width": map[string]any{"type": "integer"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			var in struct {
				MaxWidth int `json:"max_width"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			if s.opts.Host == nil {
				return "", errors.New("desktop capture is not available")
			}
			res, err := s.opts.Host.Screen(ctx)
			if err != nil {
				return "", err
			}
			if len(res.PNG) == 0 {
				return "", errors.New("empty screenshot")
			}
			if len(res.PNG) > 200*1024 {
				return "", errors.New("screenshot is larger than 200 KB")
			}
			ow, oh := res.OrigWidth, res.OrigHeight
			if ow <= 0 {
				ow = res.Width
			}
			if oh <= 0 {
				oh = res.Height
			}
			out, _ := json.Marshal(map[string]any{
				"png_base64":  base64.StdEncoding.EncodeToString(res.PNG),
				"width":       res.Width,
				"height":      res.Height,
				"orig_width":  ow,
				"orig_height": oh,
			})
			return string(out), nil
		})

	add("yy_llm_list", "List the models this desktop can run and the model a chat uses: {session_id?} returns {models:[{id,name,model,active}], current}.",
		map[string]any{
			"session_id": map[string]any{"type": "string"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			var in struct {
				SessionID string `json:"session_id"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("bad arguments: %w", err)
				}
			}
			res, err := s.opts.Host.Models(ctx, strings.TrimSpace(in.SessionID))
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		})

	add("yy_llm_pick", "Switch the model a chat uses: {session_id?, model_id} returns {ok, current}. Only picks among the configured models; it never changes the approval mode, the sandbox or trust.",
		map[string]any{
			"session_id": map[string]any{"type": "string"},
			"model_id":   map[string]any{"type": "string"},
		}, func(ctx context.Context, raw json.RawMessage, _ []string) (string, error) {
			if s.opts.Host == nil {
				return "", errors.New("no host is running")
			}
			var in struct {
				SessionID string `json:"session_id"`
				ModelID   string `json:"model_id"`
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", fmt.Errorf("bad arguments: %w", err)
			}
			in.SessionID = strings.TrimSpace(in.SessionID)
			in.ModelID = strings.TrimSpace(in.ModelID)
			if in.ModelID == "" {
				return "", errors.New("model_id is required")
			}
			label, err := s.opts.Host.PickModel(ctx, in.SessionID, in.ModelID)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]any{"ok": true, "current": label})
			return string(out), nil
		})
}

// toolAsk starts a turn for deviceID, deduplicating on client_msg_id.
func (s *Server) toolAsk(ctx context.Context, deviceID, prompt, sessionID, clientMsgID string) (string, error) {
	if s.opts.Host == nil {
		return "", errors.New("no host is running")
	}
	key := deviceID + "\x00" + clientMsgID
	if clientMsgID != "" {
		s.mu.Lock()
		prev, ok := s.dedupe[key]
		s.mu.Unlock()
		if ok {
			return prev, nil
		}
	}
	turnID := "turn_" + randomHex(6)
	s.hub.setOwner(turnID, deviceID)
	io := &turnIO{s: s, turn: turnID, device: deviceID}
	// The turn outlives the HTTP request: a phone that drops its connection
	// keeps the turn running and reconnects to poll it.
	runCtx := context.WithoutCancel(ctx)
	res, err := s.opts.Host.Ask(runCtx, AskRequest{Prompt: prompt, SessionID: sessionID, ClientMsgID: clientMsgID, TurnID: turnID, DeviceID: deviceID}, io)
	if err != nil {
		return "", err
	}
	if res.Queued {
		// The chat was busy: the turn is queued and its events will appear
		// under this turn id once it starts, so register it now.
		s.hub.ensure(turnID)
	}
	// Tie the turn to its chat so another device can follow the chat.
	s.hub.bind(turnID, res.SessionID)
	payload := map[string]any{"turn_id": turnID, "session_id": res.SessionID}
	if res.Queued {
		payload["queued"] = true
	}
	out, _ := json.Marshal(payload)
	text := string(out)
	if clientMsgID != "" {
		s.mu.Lock()
		if len(s.dedupe) > 512 {
			s.dedupe = map[string]string{}
		}
		s.dedupe[key] = text
		s.mu.Unlock()
	}
	return text, nil
}

// mcpHandler builds the streamable HTTP MCP handler; the server for each
// session is chosen from the authenticated device on the request.
func (s *Server) mcpHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		dev, ok := deviceFrom(r)
		if !ok {
			return nil
		}
		return s.toolServerFor(dev)
	}, nil)
}

// ToolScopes maps every remote tool to the scope that permits it. It is the
// single table the MCP tool face, the scope checks and the security
// commitments read.
func ToolScopes() map[string]string {
	return map[string]string{
		"yy_read_file":       ScopeRead,
		"yy_search":          ScopeRead,
		"yy_now":             ScopeRead,
		"yy_list_sessions":   ScopeRead,
		"yy_read_session":    ScopeRead,
		"yy_search_sessions": ScopeRead,
		"yy_usage":           ScopeRead,
		"yy_ws_tree":         ScopeRead,
		"yy_ws_git":          ScopeRead,
		"yy_write_file":      ScopeWrite,
		"yy_edit_file":       ScopeWrite,
		"yy_bash":            ScopeWrite,
		"yy_ask":             ScopeChat,
		"yy_turn":            ScopeChat,
		"yy_approve":         ScopeChat,
		"yy_answer":          ScopeChat,
		"yy_cancel":          ScopeChat,
		"yy_screen":          ScopeDesktop,
		"yy_llm_list":        ScopeRead,
		"yy_llm_pick":        ScopeChat,
	}
}
