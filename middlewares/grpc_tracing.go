package middlewares

import (
	"context"
	"strings"

	"go-common/tracing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// metadataTextMapCarrier adapts gRPC incoming metadata to the OTel
// TextMapCarrier interface, allowing the global propagator to extract
// trace-context headers (W3C TraceContext, B3, etc.) from gRPC calls.
type metadataTextMapCarrier struct {
	md metadata.MD
}

// Get returns the first value for the given key (header name), or "" if absent.
// gRPC metadata keys are always lower-cased.
func (c metadataTextMapCarrier) Get(key string) string {
	vals := c.md.Get(strings.ToLower(key))
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

// Set stores the value under key in the metadata map.
func (c metadataTextMapCarrier) Set(key, value string) {
	c.md.Set(strings.ToLower(key), value)
}

// Keys returns all keys present in the metadata map.
func (c metadataTextMapCarrier) Keys() []string {
	keys := make([]string, 0, len(c.md))
	for k := range c.md {
		keys = append(keys, k)
	}
	return keys
}

// UnaryServerInterceptor returns a gRPC unary server interceptor that:
//  1. Extracts an incoming trace context from gRPC metadata using the
//     globally-registered OTel propagator (W3C TraceContext / B3 / etc.).
//  2. Starts a new span (child if a parent was propagated, root otherwise)
//     via tracing.GlobalTracer().
//  3. Annotates the span with standard RPC semantic-convention attributes.
//  4. Records the handler error (if any) and sets the appropriate span status.
//  5. Ends the span after the handler returns.
//
// The global propagator must be configured before this interceptor handles
// any requests, typically in main:
//
//	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
//	    propagation.TraceContext{},
//	    propagation.Baggage{},
//	))
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		// Extract incoming metadata and use it to propagate trace context.
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			md = metadata.MD{}
		}
		ctx = otel.GetTextMapPropagator().Extract(ctx, metadataTextMapCarrier{md: md})

		// Derive service and method names from the full gRPC method path
		// (format: "/package.Service/Method").
		service, method := splitFullMethod(info.FullMethod)

		// Start a new span. If a parent was extracted above it becomes a
		// child span automatically; otherwise a root span is created.
		ctx, span := tracing.GlobalTracer().Start(ctx, info.FullMethod)
		defer span.End()

		// Standard RPC semantic-convention attributes.
		// rpc.system.name, rpc.service, rpc.method follow OpenTelemetry conventions.
		span.SetAttribute("rpc.system.name", "grpc")
		if service != "" {
			span.SetAttribute("rpc.service", service)
		}
		if method != "" {
			span.SetAttribute("rpc.method", method)
		}

		// Invoke the actual handler.
		resp, err := handler(ctx, req)

		// Map gRPC status to span status and record error details.
		grpcStatus := status.Code(err)
		span.SetAttribute("rpc.response.status_code", grpcStatus.String())

		if err != nil && grpcStatus != codes.OK {
			span.RecordError(err)
			span.SetStatus(tracing.SpanStatusError, grpcStatus.String())
		} else {
			span.SetStatus(tracing.SpanStatusOK, "")
		}

		return resp, err
	}
}

// splitFullMethod splits a gRPC full method string ("/pkg.Service/Method")
// into its service and method components. Returns empty strings on malformed input.
func splitFullMethod(fullMethod string) (service, method string) {
	// Strip leading slash.
	s := strings.TrimPrefix(fullMethod, "/")
	idx := strings.LastIndex(s, "/")
	if idx < 0 {
		return "", s
	}
	return s[:idx], s[idx+1:]
}

// Ensure metadataTextMapCarrier satisfies the propagation.TextMapCarrier interface
// at compile time.
var _ propagation.TextMapCarrier = metadataTextMapCarrier{}
