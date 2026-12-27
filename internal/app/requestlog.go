// Request diagnostics for the model-call log: which endpoint a call went to
// and a fingerprint of the request's first message, so a drop in prompt-cache
// hits can be traced to an endpoint or prefix change instead of guessed.

package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"iter"
	"net/url"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/trace"
	"yy/internal/transcript"
)

// requestInfoMiddleware records, before each model call, the endpoint host
// and a fingerprint of the request's first message on the turn's limiter, so
// the call's usage line carries them next to the token counts. It also times
// the call: the model span joins the turn's trace, its duration goes to the
// turn's limiter and the call log, and a "model" journal line ties the call
// to the trace.
func requestInfoMiddleware(baseURL string) agent.Middleware {
	host := endpointHost(baseURL)
	return agent.Hooks{
		Provider: func(next agent.RunFunc, ctx context.Context, messages []*message.Message, opts ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
			if lim := turnLimitsFrom(ctx); lim != nil {
				prefix, n := prefixFingerprint(messages)
				lim.NoteRequest(host, prefix, n, len(messages))
			}
			return func(yield func(*agent.ResponseUpdate, error) bool) {
				start := time.Now()
				tr := trace.From(ctx)
				var h trace.Handle
				if tr != nil {
					h = tr.Start("model", trace.KindModel, map[string]string{"host": host})
				}
				var callErr error
				defer func() {
					d := time.Since(start)
					if tr != nil {
						status := "ok"
						if callErr != nil {
							status = "failed"
						}
						sp := tr.Finish(h, status, nil)
						noteModelJournal(ctx, sp, host)
					}
					if lim := turnLimitsFrom(ctx); lim != nil {
						lim.NoteModelDuration(d)
					}
				}()
				for u, err := range next(ctx, messages, opts...) {
					if err != nil {
						callErr = err
					}
					if !yield(u, err) {
						return
					}
				}
			}
		},
	}
}

// noteModelJournal appends the model call's span to the chat's journal, so a
// slow call can be read back with its trace id, parent span and duration.
func noteModelJournal(ctx context.Context, sp trace.Span, host string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" || sp.SpanID == "" {
		return
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil || dir == "" {
		return
	}
	_ = session.AppendEvent(dir, session.Event{
		Type: "model", Turn: rc.turn, Text: host,
		TraceID: sp.TraceID, SpanID: sp.SpanID, ParentID: sp.ParentID, DurationMS: sp.DurationMS,
	})
}

// endpointHost is the host part of a base URL for the log line; empty when
// the URL does not parse.
func endpointHost(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return ""
	}
	return u.Host
}

// prefixFingerprint hashes the request's first message (its role and text)
// and returns the hash as 8 hex digits plus the text's byte length. A prompt
// cache hits only while the prefix stays identical, so a changed fingerprint
// explains a cache miss.
func prefixFingerprint(messages []*message.Message) (string, int) {
	if len(messages) == 0 || messages[0] == nil {
		return "", 0
	}
	m := messages[0]
	h := fnv.New64a()
	h.Write([]byte(m.Role))
	n := 0
	for _, c := range m.Contents {
		if tc, ok := c.(*message.TextContent); ok && tc != nil {
			h.Write([]byte(tc.Text))
			n += len(tc.Text)
		}
	}
	return fmt.Sprintf("%08x", h.Sum64()&0xffffffff), n
}
