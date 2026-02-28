package tracing

import (
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	otelTrace "go.opentelemetry.io/otel/trace"
)

// Config holds all configuration for the tracer.
type Config struct {
	// ServiceName is the logical name of the service emitting traces.
	// Defaults to "unknown-service".
	ServiceName string

	// ServiceVersion is the semver of the service (e.g. "1.2.3").
	ServiceVersion string

	// Environment is the deployment environment (e.g. "production", "staging").
	Environment string

	// Endpoint is the OTLP HTTP endpoint of the collector.
	// Defaults to "http://localhost:4318".
	Endpoint string

	// Insecure disables TLS for the OTLP connection.
	// Set to true for local collectors without TLS.
	Insecure bool

	// SamplingRate is the fraction of traces to sample (0.0–1.0).
	// 1.0 = always sample, 0.0 = never sample.
	// Defaults to 1.0.
	SamplingRate float64

	// ExportTimeout is the maximum duration allowed to export spans.
	// Defaults to 10 seconds.
	ExportTimeout time.Duration

	// BatchTimeout is the maximum delay before a batch of spans is exported.
	// Defaults to 5 seconds.
	BatchTimeout time.Duration

	// Headers are additional HTTP headers sent with every OTLP export request.
	// Use this to pass authentication credentials, e.g.:
	//   "Authorization": "Bearer <secret-token>"  (Elastic APM secret token)
	//   "Authorization": "ApiKey <api-key>"        (Elastic APM API key)
	Headers map[string]string

	// Exporter overrides the default OTLP exporter with a custom one.
	// Useful for testing (e.g. tracetest.NewInMemoryExporter()).
	Exporter sdktrace.SpanExporter
}

func defaultConfig() Config {
	return Config{
		ServiceName:   "unknown-service",
		Endpoint:      "http://localhost:4318",
		Insecure:      true,
		SamplingRate:  1.0,
		ExportTimeout: 10 * time.Second,
		BatchTimeout:  5 * time.Second,
	}
}

// Option is a functional option for configuring a Tracer.
type Option func(*Config)

// WithServiceName sets the logical service name attached to all spans.
func WithServiceName(name string) Option {
	return func(c *Config) {
		c.ServiceName = name
	}
}

// WithServiceVersion sets the service version attached to all spans.
func WithServiceVersion(version string) Option {
	return func(c *Config) {
		c.ServiceVersion = version
	}
}

// WithEnvironment sets the deployment environment (e.g. "production").
func WithEnvironment(env string) Option {
	return func(c *Config) {
		c.Environment = env
	}
}

// WithEndpoint sets the OTLP HTTP collector endpoint.
// Example: "http://otel-collector:4318"
func WithEndpoint(endpoint string) Option {
	return func(c *Config) {
		c.Endpoint = endpoint
	}
}

// WithInsecure disables TLS on the OTLP connection.
// Enabled by default for convenience; disable in production.
func WithInsecure(insecure bool) Option {
	return func(c *Config) {
		c.Insecure = insecure
	}
}

// WithSamplingRate sets the fraction of traces to sample (0.0–1.0).
// 1.0 means always sample, 0.0 means never sample.
func WithSamplingRate(rate float64) Option {
	return func(c *Config) {
		c.SamplingRate = rate
	}
}

// WithExportTimeout sets the maximum duration for exporting a batch of spans.
func WithExportTimeout(d time.Duration) Option {
	return func(c *Config) {
		c.ExportTimeout = d
	}
}

// WithBatchTimeout sets the maximum delay before flushing a batch of spans.
func WithBatchTimeout(d time.Duration) Option {
	return func(c *Config) {
		c.BatchTimeout = d
	}
}

// WithHeaders sets extra HTTP headers on every OTLP export request.
// The primary use-case is authentication with managed collectors such as
// Elastic APM or Grafana Cloud.
//
// Elastic APM examples:
//
//	tracing.WithHeaders(map[string]string{"Authorization": "Bearer " + secretToken})
//	tracing.WithHeaders(map[string]string{"Authorization": "ApiKey " + apiKey})
func WithHeaders(headers map[string]string) Option {
	return func(c *Config) {
		c.Headers = headers
	}
}

// WithExporter sets a custom SpanExporter, overriding the default OTLP exporter.
// Primarily useful for testing.
func WithExporter(e sdktrace.SpanExporter) Option {
	return func(c *Config) {
		c.Exporter = e
	}
}

// SpanStartOption is a functional option for configuring individual span creation.
// It wraps otel trace.SpanStartOption for a decoupled interface.
type SpanStartOption = otelTrace.SpanStartOption
