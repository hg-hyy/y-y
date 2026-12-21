package orchestrator

import "context"

// context keys: the task contract, the current span and the trace travel in
// the context so the executor and the code it calls (the subagent gate, the
// app's span writer) can read them without extra parameters.
type (
	taskKey  struct{}
	spanKey  struct{}
	traceKey struct{}
	boardKey struct{}
)

// WithTask puts a task contract in the context.
func WithTask(ctx context.Context, t Task) context.Context {
	return context.WithValue(ctx, taskKey{}, t)
}

// TaskFrom returns the task contract carried by ctx, if any.
func TaskFrom(ctx context.Context) (Task, bool) {
	t, ok := ctx.Value(taskKey{}).(Task)
	return t, ok
}

// WithSpan puts the current span in the context.
func WithSpan(ctx context.Context, sp *Span) context.Context {
	return context.WithValue(ctx, spanKey{}, sp)
}

// SpanFrom returns the current span carried by ctx, if any.
func SpanFrom(ctx context.Context) *Span {
	sp, _ := ctx.Value(spanKey{}).(*Span)
	return sp
}

// WithTrace puts a trace in the context.
func WithTrace(ctx context.Context, tr *Trace) context.Context {
	return context.WithValue(ctx, traceKey{}, tr)
}

// TraceFrom returns the trace carried by ctx, if any.
func TraceFrom(ctx context.Context) *Trace {
	tr, _ := ctx.Value(traceKey{}).(*Trace)
	return tr
}

// WithBoard puts the run's shared task board in the context.
func WithBoard(ctx context.Context, b *Board) context.Context {
	return context.WithValue(ctx, boardKey{}, b)
}

// BoardFrom returns the shared task board carried by ctx, if any. An
// executor uses it to post a message or read another task's entry.
func BoardFrom(ctx context.Context) *Board {
	b, _ := ctx.Value(boardKey{}).(*Board)
	return b
}
