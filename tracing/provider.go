package tracing

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	otelTrace "go.opentelemetry.io/otel/trace"
)

var (
	globalMu     sync.RWMutex
	globalTracer Tracer = noopTracer{}
)

// SetGlobalTracer registers t as the process-wide default Tracer.
// This is intended to be called once during application startup, after
// NewTracer succeeds. Middleware and library code can then call
// GlobalTracer() without needing a direct dependency on the tracer instance.
func SetGlobalTracer(t Tracer) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalTracer = t
}

// GlobalTracer returns the process-wide Tracer set by SetGlobalTracer.
// If SetGlobalTracer has not been called, it returns a no-op Tracer that
// produces valid but unrecorded spans — safe to use without panicking.
func GlobalTracer() Tracer {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalTracer
}

// noopTracer is a Tracer that does nothing. It is the default global tracer
// before SetGlobalTracer is called, ensuring library code never panics.
type noopTracer struct{}

func (noopTracer) Start(ctx context.Context, _ string, _ ...SpanStartOption) (context.Context, Span) {
	return ctx, noopSpan{}
}

func (noopTracer) ForceFlush(_ context.Context) error { return nil }
func (noopTracer) Shutdown(_ context.Context) error   { return nil }

// noopSpan is a Span that discards all operations silently.
// It fully satisfies the Span interface so callers never need nil checks.
type noopSpan struct{}

func (noopSpan) End()                                       {}
func (noopSpan) SetAttribute(_ string, _ any)               {}
func (noopSpan) RecordError(_ error)                        {}
func (noopSpan) SetStatus(_ SpanStatusCode, _ string)       {}
func (noopSpan) AddEvent(_ string, _ ...attribute.KeyValue) {}
func (noopSpan) SpanContext() otelTrace.SpanContext         { return otelTrace.SpanContext{} }
func (noopSpan) Unwrap() otelTrace.Span                     { return nil }
