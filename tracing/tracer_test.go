package tracing_test

import (
"context"
"errors"
"testing"
"time"

"go-common/tracing"

"go.opentelemetry.io/otel/attribute"
"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// newTestTracer creates a Tracer backed by an in-memory exporter.
// Tests must call tr.ForceFlush(ctx) before asserting on exp.GetSpans().
func newTestTracer(t *testing.T, opts ...tracing.Option) (tracing.Tracer, *tracetest.InMemoryExporter) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	defaultOpts := []tracing.Option{
		tracing.WithServiceName("test-service"),
		tracing.WithExporter(exp),
	}
	tr, err := tracing.NewTracer(append(defaultOpts, opts...)...)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tr.Shutdown(ctx)
	})
	return tr, exp
}

func flush(t *testing.T, tr tracing.Tracer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tr.ForceFlush(ctx); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
}

// --- NewTracer ---

func TestNewTracer_DefaultOptions(t *testing.T) {
	tr, _ := newTestTracer(t)
	if tr == nil {
		t.Fatal("expected non-nil Tracer")
	}
}

func TestNewTracer_InvalidSamplingRate(t *testing.T) {
	_, err := tracing.NewTracer(
tracing.WithExporter(tracetest.NewInMemoryExporter()),
		tracing.WithSamplingRate(-0.5),
	)
	if err != nil {
		t.Fatalf("expected no error for negative sampling rate, got %v", err)
	}

	_, err = tracing.NewTracer(
tracing.WithExporter(tracetest.NewInMemoryExporter()),
		tracing.WithSamplingRate(1.5),
	)
	if err != nil {
		t.Fatalf("expected no error for rate > 1, got %v", err)
	}
}

// --- Start / End span lifecycle ---

func TestTracer_StartEnd_RecordsSpan(t *testing.T) {
	tr, exp := newTestTracer(t)

	ctx, span := tr.Start(context.Background(), "my-operation")
	if ctx == nil {
		t.Fatal("Start returned nil context")
	}
	if span == nil {
		t.Fatal("Start returned nil span")
	}
	span.End()
	flush(t, tr)

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected 1 recorded span, got %d", len(spans))
	}
	if spans[0].Name != "my-operation" {
		t.Errorf("expected span name %q, got %q", "my-operation", spans[0].Name)
	}
}

func TestTracer_NestedSpans_ParentChild(t *testing.T) {
	tr, exp := newTestTracer(t)

	ctx, parent := tr.Start(context.Background(), "parent")
	_, child := tr.Start(ctx, "child")
	child.End()
	parent.End()
	flush(t, tr)

	spans := exp.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(spans))
	}

	var parentStub, childStub tracetest.SpanStub
	for _, s := range spans {
		switch s.Name {
		case "parent":
			parentStub = s
		case "child":
			childStub = s
		}
	}
	if !parentStub.SpanContext.IsValid() || !childStub.SpanContext.IsValid() {
		t.Fatal("could not find both parent and child spans")
	}
	if childStub.Parent.SpanID() != parentStub.SpanContext.SpanID() {
		t.Errorf("child parent ID mismatch: got %s, want %s",
childStub.Parent.SpanID(), parentStub.SpanContext.SpanID())
	}
}

// --- Span attributes ---

func TestSpan_SetAttribute(t *testing.T) {
	tr, exp := newTestTracer(t)

	_, span := tr.Start(context.Background(), "attr-test")
	span.SetAttribute("user.id", "u-123")
	span.SetAttribute("request.count", 42)
	span.SetAttribute("feature.enabled", true)
	span.End()
	flush(t, tr)

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}

	attrMap := make(map[string]any)
	for _, a := range spans[0].Attributes {
		attrMap[string(a.Key)] = a.Value.AsInterface()
	}

	if attrMap["user.id"] != "u-123" {
		t.Errorf("user.id: got %v, want %q", attrMap["user.id"], "u-123")
	}
	if attrMap["request.count"] != int64(42) {
		t.Errorf("request.count: got %v, want 42", attrMap["request.count"])
	}
	if attrMap["feature.enabled"] != true {
		t.Errorf("feature.enabled: got %v, want true", attrMap["feature.enabled"])
	}
}

// --- RecordError ---

func TestSpan_RecordError(t *testing.T) {
	tr, exp := newTestTracer(t)

	_, span := tr.Start(context.Background(), "error-test")
	span.RecordError(errors.New("something went wrong"))
	span.End()
	flush(t, tr)

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	events := spans[0].Events
	if len(events) == 0 {
		t.Fatal("expected at least one event (error) on span")
	}
	if events[0].Name != "exception" {
		t.Errorf("expected event name %q, got %q", "exception", events[0].Name)
	}
}

func TestSpan_RecordError_Nil_IsNoOp(t *testing.T) {
	tr, exp := newTestTracer(t)

	_, span := tr.Start(context.Background(), "nil-error-test")
	span.RecordError(nil)
	span.End()
	flush(t, tr)

	spans := exp.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected 1 span")
	}
	if len(spans[0].Events) != 0 {
		t.Error("expected no events when RecordError(nil) is called")
	}
}

// --- SetStatus ---

func TestSpan_SetStatus(t *testing.T) {
	tests := []struct {
		name string
		code tracing.SpanStatusCode
	}{
		{"ok", tracing.SpanStatusOK},
		{"error", tracing.SpanStatusError},
		{"unset", tracing.SpanStatusUnset},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
tr, _ := newTestTracer(t)
_, span := tr.Start(context.Background(), "status-test")
			span.SetStatus(tc.code, "description")
			span.End()
		})
	}
}

// --- AddEvent ---

func TestSpan_AddEvent(t *testing.T) {
	tr, exp := newTestTracer(t)

	_, span := tr.Start(context.Background(), "event-test")
	span.AddEvent("cache.miss", attribute.String("cache.key", "orders:42"))
	span.End()
	flush(t, tr)

	spans := exp.GetSpans()
	events := spans[0].Events
	if len(events) == 0 {
		t.Fatal("expected at least one event")
	}
	if events[0].Name != "cache.miss" {
		t.Errorf("expected event name %q, got %q", "cache.miss", events[0].Name)
	}
}

// --- SpanContext ---

func TestSpan_SpanContext_IsValid(t *testing.T) {
	tr, _ := newTestTracer(t)

	_, span := tr.Start(context.Background(), "ctx-test")
	sc := span.SpanContext()
	if !sc.IsValid() {
		t.Error("expected valid SpanContext after Start")
	}
	span.End()
}

// --- ForceFlush ---

func TestTracer_ForceFlush(t *testing.T) {
	tr, exp := newTestTracer(t)

	_, span := tr.Start(context.Background(), "flush-test")
	span.End()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tr.ForceFlush(ctx); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
	if len(exp.GetSpans()) == 0 {
		t.Error("expected spans to be flushed after ForceFlush")
	}
}

// --- Shutdown ---

func TestTracer_Shutdown(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tr, err := tracing.NewTracer(
tracing.WithServiceName("shutdown-test"),
tracing.WithExporter(exp),
)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}

	_, span := tr.Start(context.Background(), "before-shutdown")
	span.End()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tr.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

// --- Global tracer ---

func TestGlobalTracer_DefaultIsNoop(t *testing.T) {
	gt := tracing.GlobalTracer()
	ctx, span := gt.Start(context.Background(), "noop-span")
	if ctx == nil {
		t.Error("noop tracer returned nil context")
	}
	span.SetAttribute("k", "v")
	span.RecordError(errors.New("err"))
	span.AddEvent("ev")
	span.End()

	flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gt.ForceFlush(flushCtx); err != nil {
		t.Fatalf("noop ForceFlush: %v", err)
	}
}

func TestGlobalTracer_SetAndGet(t *testing.T) {
	tr, _ := newTestTracer(t)
	tracing.SetGlobalTracer(tr)

	got := tracing.GlobalTracer()
	if got != tr {
		t.Error("GlobalTracer did not return the tracer set by SetGlobalTracer")
	}
}

// --- Sampling ---

func TestTracer_NeverSample_ProducesNoSpans(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tr, err := tracing.NewTracer(
tracing.WithExporter(exp),
tracing.WithSamplingRate(0),
)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tr.Shutdown(ctx)
	}()

	_, span := tr.Start(context.Background(), "unsampled")
	span.End()
	flush(t, tr)

	if len(exp.GetSpans()) != 0 {
		t.Errorf("expected 0 spans with SamplingRate=0, got %d", len(exp.GetSpans()))
	}
}
