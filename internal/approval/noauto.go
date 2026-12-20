package approval

import "context"

type noAutoKey struct{}

// WithNoAuto marks a turn that must never run on remembered or standing
// allows and never inherits Auto or Unsafe: a remote turn. Its calls that
// need approval always go to Ask (AskAll), and the desktop's remembered
// rules are ignored.
func WithNoAuto(ctx context.Context) context.Context {
	return context.WithValue(ctx, noAutoKey{}, true)
}

// NoAuto reports whether ctx is a no-auto (remote) turn.
func NoAuto(ctx context.Context) bool {
	v, _ := ctx.Value(noAutoKey{}).(bool)
	return v
}

// ModeFor is the approval mode a turn actually runs in: AskAll when ctx is
// marked NoAuto, else fallback.
func ModeFor(ctx context.Context, fallback Mode) Mode {
	if NoAuto(ctx) {
		return AskAll
	}
	return fallback
}
