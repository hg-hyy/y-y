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

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
)

// requestInfoMiddleware records, before each model call, the endpoint host
// and a fingerprint of the request's first message on the turn's limiter, so
// the call's usage line carries them next to the token counts.
func requestInfoMiddleware(baseURL string) agent.Middleware {
	host := endpointHost(baseURL)
	return agent.Hooks{
		Provider: func(next agent.RunFunc, ctx context.Context, messages []*message.Message, opts ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
			if lim := turnLimitsFrom(ctx); lim != nil {
				prefix, n := prefixFingerprint(messages)
				lim.NoteRequest(host, prefix, n, len(messages))
			}
			return next(ctx, messages, opts...)
		},
	}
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
