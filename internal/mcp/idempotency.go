package mcp

import "context"

// idempotencyKey carries the external idempotency key of a side-effecting
// tool call through the context, from the resilience middleware down to the
// MCP transport.
type idempotencyKey struct{}

// WithIdempotencyKey returns ctx carrying the idempotency key sent with an
// MCP call: in the request's _meta and, over HTTP, as the Idempotency-Key
// header. An empty key leaves ctx unchanged.
func WithIdempotencyKey(ctx context.Context, key string) context.Context {
	if key == "" {
		return ctx
	}
	return context.WithValue(ctx, idempotencyKey{}, key)
}

// withoutIdempotencyKey returns ctx with any idempotency key removed, so a
// session handshake does not send the key meant for the tool call.
func withoutIdempotencyKey(ctx context.Context) context.Context {
	return context.WithValue(ctx, idempotencyKey{}, "")
}

// IdempotencyKeyFrom returns the idempotency key carried by ctx, or "" when
// there is none.
func IdempotencyKeyFrom(ctx context.Context) string {
	key, _ := ctx.Value(idempotencyKey{}).(string)
	return key
}
