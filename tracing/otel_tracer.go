package tracing

import (
	"context"
	"fmt"
	"net/url"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	otelTrace "go.opentelemetry.io/otel/trace"
)

// otelTracer is the concrete Tracer implementation backed by the OTel SDK.
type otelTracer struct {
	provider *sdktrace.TracerProvider
	tracer   otelTrace.Tracer
	cfg      Config
}

// NewTracer creates and configures a new Tracer using the OpenTelemetry SDK.
// It builds an OTLP HTTP exporter (unless overridden via WithExporter),
// attaches a batch span processor, and registers resource attributes
// (service name, version, environment) per OTel semantic conventions.
//
// The caller is responsible for calling Shutdown on application exit:
//
//	t, err := tracing.NewTracer(tracing.WithServiceName("my-svc"))
//	if err != nil { log.Fatal(err) }
//	defer t.Shutdown(ctx)
func NewTracer(opts ...Option) (Tracer, error) {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}

	exporter, err := buildExporter(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("tracing: build exporter: %w", err)
	}

	res, err := buildResource(cfg)
	if err != nil {
		return nil, fmt.Errorf("tracing: build resource: %w", err)
	}

	sampler := buildSampler(cfg.SamplingRate)

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter,
			sdktrace.WithExportTimeout(cfg.ExportTimeout),
			sdktrace.WithBatchTimeout(cfg.BatchTimeout),
		),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)

	// Register as the global OTel provider so instrumentation libraries
	// (e.g. otelhttp, otelgrpc) pick it up automatically.
	otel.SetTracerProvider(provider)

	tracer := provider.Tracer(cfg.ServiceName)

	return &otelTracer{
		provider: provider,
		tracer:   tracer,
		cfg:      cfg,
	}, nil
}

// Start creates a new child span derived from ctx. If ctx carries an existing
// span, the new span becomes its child; otherwise a new root trace is started.
func (t *otelTracer) Start(ctx context.Context, spanName string, opts ...SpanStartOption) (context.Context, Span) {
	ctx, s := t.tracer.Start(ctx, spanName, opts...)
	return ctx, newSpan(s)
}

// ForceFlush flushes all buffered spans to the exporter immediately.
func (t *otelTracer) ForceFlush(ctx context.Context) error {
	if err := t.provider.ForceFlush(ctx); err != nil {
		return fmt.Errorf("tracing: force flush: %w", err)
	}
	return nil
}

// Shutdown flushes all buffered spans and shuts down the TracerProvider.
// Must be called once on application exit.
func (t *otelTracer) Shutdown(ctx context.Context) error {
	if err := t.provider.Shutdown(ctx); err != nil {
		return fmt.Errorf("tracing: shutdown: %w", err)
	}
	return nil
}

// buildExporter returns the configured SpanExporter.
// If Config.Exporter is set it is used directly (useful for tests).
// Otherwise an OTLP HTTP exporter is constructed from Config.Endpoint.
func buildExporter(ctx context.Context, cfg Config) (sdktrace.SpanExporter, error) {
	if cfg.Exporter != nil {
		return cfg.Exporter, nil
	}

	u, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint %q: %w", cfg.Endpoint, err)
	}

	httpOpts := []otlptracehttp.Option{
		otlptracehttp.WithEndpointURL(cfg.Endpoint),
	}

	if u.Scheme == "http" || cfg.Insecure {
		httpOpts = append(httpOpts, otlptracehttp.WithInsecure())
	}

	if len(cfg.Headers) > 0 {
		httpOpts = append(httpOpts, otlptracehttp.WithHeaders(cfg.Headers))
	}

	return otlptracehttp.New(ctx, httpOpts...)
}

// buildResource constructs the OTel Resource with service metadata.
func buildResource(cfg Config) (*resource.Resource, error) {
	base, err := resource.New(
		context.Background(),
		resource.WithSchemaURL(semconv.SchemaURL),
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
			semconv.DeploymentEnvironmentName(cfg.Environment),
		),
	)
	if err != nil {
		return nil, err
	}

	return resource.Merge(resource.Default(), base)
}

// buildSampler returns a sampler matching the configured rate.
func buildSampler(rate float64) sdktrace.Sampler {
	switch {
	case rate <= 0:
		return sdktrace.NeverSample()
	case rate >= 1:
		return sdktrace.AlwaysSample()
	default:
		return sdktrace.TraceIDRatioBased(rate)
	}
}
