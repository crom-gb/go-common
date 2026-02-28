package tracing

import "context"

// Tracer is the primary interface for distributed tracing. It is responsible
// for creating and managing spans within a trace. Implementations are expected
// to be safe for concurrent use.
//
// Typical usage:
//
//	t, err := tracing.NewTracer(
//	    tracing.WithServiceName("order-service"),
//	    tracing.WithEndpoint("http://otel-collector:4318"),
//	)
//	if err != nil { ... }
//	defer t.Shutdown(ctx)
//
//	ctx, span := t.Start(ctx, "process-order")
//	defer span.End()
type Tracer interface {
	// Start creates a new span with the given name and returns an updated
	// context that carries the span, along with the span itself.
	// The caller must always call span.End() — use defer for safety.
	Start(ctx context.Context, spanName string, opts ...SpanStartOption) (context.Context, Span)

	// ForceFlush flushes all buffered but not yet exported spans.
	// Useful in tests and graceful shutdown scenarios before Shutdown is called.
	ForceFlush(ctx context.Context) error

	// Shutdown flushes all pending spans and releases resources.
	// It should be called once on application exit (typically via defer in main).
	Shutdown(ctx context.Context) error
}
