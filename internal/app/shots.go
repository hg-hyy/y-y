package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"iter"
	"sync"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
)

// shot is a picture a tool took - a browser page or the desktop - waiting to
// be shown to the model on its next step.
type shot struct {
	Data      []byte
	MediaType string
	Name      string
	W, H      int
	// Note is the sentence that goes with the picture in the user message.
	Note string
}

// shotCallKey is the context key under which the function hook passes a tool
// call's ID to the tool, so the tool can leave its picture for the provider
// middleware.
type shotCallKey struct{}

func withShotCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, shotCallKey{}, id)
}

// shotCallID returns the ID of the function call the context runs for, or ""
// outside a tool call.
func shotCallID(ctx context.Context) string {
	id, _ := ctx.Value(shotCallKey{}).(string)
	return id
}

// shotStore holds the pictures tools took until the provider middleware hands
// them to the model, keyed by the ID of the tool call that took them. A
// picture is handed over once: a later step sees the call's text result, not
// the image again.
type shotStore struct {
	mu      sync.Mutex
	pending map[string][]*shot
}

func newShotStore() *shotStore { return &shotStore{pending: map[string][]*shot{}} }

// put keeps a picture a tool took under the ID of the call that took it.
func (s *shotStore) put(callID string, sh *shot) {
	if callID == "" || sh == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[callID] = append(s.pending[callID], sh)
}

// take returns the pictures of one call and forgets them, so they are
// attached to one model call only.
func (s *shotStore) take(callID string) []*shot {
	if callID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pics := s.pending[callID]
	delete(s.pending, callID)
	return pics
}

// imageSize reads a picture's pixel size from its header.
func imageSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// shotMessage is the user message that carries a picture to the model: the
// note, then the image itself, which the OpenAI provider turns into an
// image_url part.
func shotMessage(sh *shot) *message.Message {
	return &message.Message{
		Role: message.RoleUser,
		Contents: []message.Content{
			&message.TextContent{Text: sh.Note},
			&message.DataContent{
				Name:      sh.Name,
				MediaType: sh.MediaType,
				Data:      base64.StdEncoding.EncodeToString(sh.Data),
			},
		},
	}
}

// shotMiddleware shows the pictures tools take to the model. Chat completions
// tool messages carry text only, so the picture rides in a user message right
// after the tool results of the same step: the function hook puts each call's
// ID into the tool's context, the tool leaves its picture under that ID, and
// the provider hook picks it up by the CallID of the tool result. The tool
// result's text is not touched, so nothing extra is kept in the transcript.
func (a *app) shotMiddleware() agent.Middleware {
	return agent.Hooks{
		Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
			if inv != nil && inv.CallID != "" {
				ctx = withShotCallID(ctx, inv.CallID)
			}
			return next(ctx)
		},
		Provider: func(next agent.RunFunc, ctx context.Context, messages []*message.Message, opts ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
			if a.shots == nil {
				return next(ctx, messages, opts...)
			}
			var pics []*message.Message
			for _, m := range messages {
				if m == nil || m.Role != message.RoleTool {
					continue
				}
				for _, c := range m.Contents {
					fr, ok := c.(*message.FunctionResultContent)
					if !ok || fr == nil {
						continue
					}
					if shots := a.shots.take(fr.CallID); len(shots) > 0 {
						for _, sh := range shots {
							pics = append(pics, shotMessage(sh))
						}
					}
				}
			}
			if len(pics) == 0 {
				return next(ctx, messages, opts...)
			}
			out := make([]*message.Message, 0, len(messages)+len(pics))
			out = append(out, messages...)
			out = append(out, pics...)
			return next(ctx, out, opts...)
		},
	}
}
