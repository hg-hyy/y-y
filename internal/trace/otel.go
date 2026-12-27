package trace

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// ExportOTel emits the spans of one turn through the global OpenTelemetry
// tracer, keeping the parent/child tree under the turn span. It is best
// effort: a panicking provider is recovered and returned as an error, so the
// caller can log it and telemetry never takes the turn down.
func ExportOTel(ctx context.Context, spans []Span) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("otel export: %v", r)
		}
	}()
	if len(spans) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tracer := otel.Tracer("yy")
	ctxBySpan := make(map[string]context.Context, len(spans))
	for _, sp := range spans {
		parent := ctx
		if sp.ParentID != "" {
			if p, ok := ctxBySpan[sp.ParentID]; ok {
				parent = p
			}
		}
		start := time.UnixMilli(sp.StartMS)
		sctx, os := tracer.Start(parent, sp.Name,
			oteltrace.WithTimestamp(start),
			oteltrace.WithSpanKind(oteltrace.SpanKindInternal),
			oteltrace.WithAttributes(spanAttributes(sp)...))
		ctxBySpan[sp.SpanID] = sctx
		end := start.Add(time.Duration(sp.DurationMS) * time.Millisecond)
		os.End(oteltrace.WithTimestamp(end))
	}
	return nil
}

// spanAttributes turns a span's identity, kind, status and attributes into
// OpenTelemetry attributes.
func spanAttributes(sp Span) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		attribute.String("yy.trace_id", sp.TraceID),
		attribute.String("yy.span_id", sp.SpanID),
		attribute.String("yy.kind", sp.Kind),
		attribute.String("yy.status", sp.Status),
	}
	for k, v := range sp.Attrs {
		attrs = append(attrs, attribute.String("yy."+k, v))
	}
	return attrs
}
