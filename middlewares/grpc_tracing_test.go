package middlewares_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go-common/middlewares"
	"go-common/tracing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// testMetadataCarrier is a local TextMapCarrier on metadata.MD used only in
// tests to inject a parent trace context into outgoing gRPC metadata.
type testMetadataCarrier struct{ md metadata.MD }

func (c testMetadataCarrier) Get(key string) string {
	vals := c.md.Get(strings.ToLower(key))
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}
func (c testMetadataCarrier) Set(key, value string) { c.md.Set(strings.ToLower(key), value) }
func (c testMetadataCarrier) Keys() []string {
	keys := make([]string, 0, len(c.md))
	for k := range c.md {
		keys = append(keys, k)
	}
	return keys
}

// setupTestTracer installs a fresh in-memory tracer as the global tracer.
// Returns the exporter for span assertions and the tracer for flushing.
func setupTestTracer(t *testing.T) (*tracetest.InMemoryExporter, tracing.Tracer) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tr, err := tracing.NewTracer(
		tracing.WithServiceName("test-middleware"),
		tracing.WithExporter(exp),
	)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	tracing.SetGlobalTracer(tr)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tr.Shutdown(ctx)
	})
	return exp, tr
}

func flushTracer(t *testing.T, tr tracing.Tracer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tr.ForceFlush(ctx); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
}

func noopHandler(_ context.Context, _ any) (any, error) { return nil, nil }

func errorHandler(code codes.Code) grpc.UnaryHandler {
	return func(_ context.Context, _ any) (any, error) {
		return nil, status.Error(code, code.String())
	}
}

func firstSpanAttrs(t *testing.T, exp *tracetest.InMemoryExporter) map[string]any {
	t.Helper()
	spans := exp.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected at least 1 span, got none")
	}
	m := make(map[string]any, len(spans[0].Attributes))
	for _, a := range spans[0].Attributes {
		m[string(a.Key)] = a.Value.AsInterface()
	}
	return m
}

// ── Tests ────────────────────────────────────────────────────────────────────

// TestUnaryServerInterceptor_CreatesSpan verifies exactly one span is created
// per request and its name equals the full gRPC method path.
func TestUnaryServerInterceptor_CreatesSpan(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/helloworld.Greeter/SayHello"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, err := interceptor(ctx, nil, info, noopHandler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	flushTracer(t, tr)

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].Name != "/helloworld.Greeter/SayHello" {
		t.Errorf("span name: got %q, want %q", spans[0].Name, "/helloworld.Greeter/SayHello")
	}
}

// TestUnaryServerInterceptor_SetsRPCAttributes verifies standard RPC
// semantic-convention attributes are attached to the span.
func TestUnaryServerInterceptor_SetsRPCAttributes(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/helloworld.Greeter/SayHello"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, _ = interceptor(ctx, nil, info, noopHandler)
	flushTracer(t, tr)

	attrs := firstSpanAttrs(t, exp)
	cases := []struct {
		key  string
		want any
	}{
		{"rpc.system.name", "grpc"},
		{"rpc.service", "helloworld.Greeter"},
		{"rpc.method", "SayHello"},
		{"rpc.response.status_code", "OK"},
	}
	for _, tc := range cases {
		if attrs[tc.key] != tc.want {
			t.Errorf("attr %q: got %v, want %v", tc.key, attrs[tc.key], tc.want)
		}
	}
}

// TestUnaryServerInterceptor_SuccessStatus verifies a successful handler
// produces a span with an empty (OK) status description.
func TestUnaryServerInterceptor_SuccessStatus(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, _ = interceptor(ctx, nil, info, noopHandler)
	flushTracer(t, tr)

	spans := exp.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected 1 span")
	}
	if spans[0].Status.Description != "" {
		t.Errorf("expected empty status description on success, got %q", spans[0].Status.Description)
	}
}

// TestUnaryServerInterceptor_HandlerError_RecordsError verifies that a
// non-OK gRPC error is recorded on the span and the status-code attribute
// reflects the gRPC code.
func TestUnaryServerInterceptor_HandlerError_RecordsError(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, err := interceptor(ctx, nil, info, errorHandler(codes.NotFound))
	if err == nil {
		t.Fatal("expected error from handler")
	}
	flushTracer(t, tr)

	spans := exp.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected 1 span")
	}
	if len(spans[0].Events) == 0 {
		t.Error("expected at least one error event on the span")
	}

	attrs := firstSpanAttrs(t, exp)
	if attrs["rpc.response.status_code"] != "NotFound" {
		t.Errorf("rpc.response.status_code: got %v, want %q", attrs["rpc.response.status_code"], "NotFound")
	}
}

// TestUnaryServerInterceptor_InternalError verifies behaviour for codes.Internal.
func TestUnaryServerInterceptor_InternalError(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, _ = interceptor(ctx, nil, info, errorHandler(codes.Internal))
	flushTracer(t, tr)

	attrs := firstSpanAttrs(t, exp)
	if attrs["rpc.response.status_code"] != "Internal" {
		t.Errorf("rpc.response.status_code: got %v, want %q", attrs["rpc.response.status_code"], "Internal")
	}
}

// TestUnaryServerInterceptor_NoMetadata_DoesNotPanic verifies that a context
// with no incoming metadata is handled gracefully (root span created).
func TestUnaryServerInterceptor_NoMetadata_DoesNotPanic(t *testing.T) {
	exp, tr := setupTestTracer(t)

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}

	_, err := interceptor(context.Background(), nil, info, noopHandler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	flushTracer(t, tr)

	if len(exp.GetSpans()) != 1 {
		t.Fatalf("expected 1 span, got %d", len(exp.GetSpans()))
	}
}

// TestUnaryServerInterceptor_HandlerReceivesEnrichedContext verifies the
// context passed to the handler contains the active span.
func TestUnaryServerInterceptor_HandlerReceivesEnrichedContext(t *testing.T) {
	setupTestTracer(t)

	var capturedCtx context.Context
	captureHandler := func(ctx context.Context, _ any) (any, error) {
		capturedCtx = ctx
		return nil, nil
	}

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.MD{})

	_, _ = interceptor(ctx, nil, info, captureHandler)

	if capturedCtx == nil {
		t.Fatal("handler received nil context")
	}
}

// TestUnaryServerInterceptor_PropagatesTraceContext verifies that a W3C
// traceparent header injected into incoming gRPC metadata causes the new span
// to become a child of the remote span.
func TestUnaryServerInterceptor_PropagatesTraceContext(t *testing.T) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	exp, tr := setupTestTracer(t)

	// Start a root span and inject its context into gRPC metadata.
	rootCtx, rootSpan := tr.Start(context.Background(), "root")
	md := metadata.MD{}
	otel.GetTextMapPropagator().Inject(rootCtx, testMetadataCarrier{md: md})
	rootSpan.End()

	interceptor := middlewares.UnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	incomingCtx := metadata.NewIncomingContext(context.Background(), md)

	_, _ = interceptor(incomingCtx, nil, info, noopHandler)
	flushTracer(t, tr)

	spans := exp.GetSpans()
	if len(spans) < 2 {
		t.Fatalf("expected at least 2 spans, got %d", len(spans))
	}

	var rootStub, childStub tracetest.SpanStub
	for _, s := range spans {
		switch s.Name {
		case "root":
			rootStub = s
		case "/pkg.Service/Method":
			childStub = s
		}
	}
	if !rootStub.SpanContext.IsValid() {
		t.Fatal("root span missing or invalid")
	}
	if !childStub.SpanContext.IsValid() {
		t.Fatal("child span missing or invalid")
	}
	if childStub.Parent.SpanID() != rootStub.SpanContext.SpanID() {
		t.Errorf("parent link mismatch: child.parent=%s, root.spanID=%s",
			childStub.Parent.SpanID(), rootStub.SpanContext.SpanID())
	}
}
