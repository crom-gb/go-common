package tracing

import (
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	otelTrace "go.opentelemetry.io/otel/trace"
)

// Span represents a single unit of work or operation within a trace.
// It wraps the OpenTelemetry trace.Span, exposing a focused surface for
// common span operations used across services.
type Span interface {
	// End marks the span as complete. Always call this (typically via defer).
	End()

	// SetAttribute attaches a key-value attribute to the span.
	SetAttribute(key string, value any)

	// RecordError records an error as an event on the span without
	// automatically setting the span status to error.
	RecordError(err error)

	// SetStatus sets the status of the span (Unset, Ok, or Error).
	SetStatus(code SpanStatusCode, description string)

	// AddEvent adds a named event with optional attributes to the span.
	AddEvent(name string, attrs ...attribute.KeyValue)

	// SpanContext returns the SpanContext of the span, which contains
	// the TraceID and SpanID for propagation.
	SpanContext() otelTrace.SpanContext

	// Unwrap returns the underlying otel trace.Span for advanced use cases.
	Unwrap() otelTrace.Span
}

// SpanStatusCode maps to the OpenTelemetry span status codes.
type SpanStatusCode int

const (
	// SpanStatusUnset is the default status (not explicitly set).
	SpanStatusUnset SpanStatusCode = iota
	// SpanStatusOK indicates the span completed successfully.
	SpanStatusOK
	// SpanStatusError indicates the span completed with an error.
	SpanStatusError
)

// otelSpan is the concrete implementation of Span backed by otel trace.Span.
type otelSpan struct {
	inner otelTrace.Span
}

func newSpan(s otelTrace.Span) Span {
	return &otelSpan{inner: s}
}

func (s *otelSpan) End() {
	s.inner.End()
}

func (s *otelSpan) SetAttribute(key string, value any) {
	s.inner.SetAttributes(anyToKeyValue(key, value))
}

func (s *otelSpan) RecordError(err error) {
	if err == nil {
		return
	}
	s.inner.RecordError(err)
}

func (s *otelSpan) SetStatus(code SpanStatusCode, description string) {
	s.inner.SetStatus(toOtelCode(code), description)
}

func (s *otelSpan) AddEvent(name string, attrs ...attribute.KeyValue) {
	s.inner.AddEvent(name, otelTrace.WithAttributes(attrs...))
}

func (s *otelSpan) SpanContext() otelTrace.SpanContext {
	return s.inner.SpanContext()
}

func (s *otelSpan) Unwrap() otelTrace.Span {
	return s.inner
}

// anyToKeyValue converts a string key and any value to an OTel attribute.KeyValue.
func anyToKeyValue(key string, value any) attribute.KeyValue {
	switch v := value.(type) {
	case string:
		return attribute.String(key, v)
	case int:
		return attribute.Int(key, v)
	case int64:
		return attribute.Int64(key, v)
	case float64:
		return attribute.Float64(key, v)
	case bool:
		return attribute.Bool(key, v)
	case []string:
		return attribute.StringSlice(key, v)
	case []int64:
		return attribute.Int64Slice(key, v)
	case []float64:
		return attribute.Float64Slice(key, v)
	case []bool:
		return attribute.BoolSlice(key, v)
	default:
		return attribute.String(key, "unsupported_type")
	}
}

func toOtelCode(code SpanStatusCode) codes.Code {
	switch code {
	case SpanStatusOK:
		return codes.Ok
	case SpanStatusError:
		return codes.Error
	default:
		return codes.Unset
	}
}
