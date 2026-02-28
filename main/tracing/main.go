package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"go-common/tracing"

	"go.opentelemetry.io/otel/attribute"
)

// Elastic APM OTLP configuration via environment variables:
//
//	APM_SERVER_URL   – base URL of the APM server (default: http://localhost:8200)
//	APM_SECRET_TOKEN – secret token auth  (Bearer <token>)
//	APM_API_KEY      – API key auth, base64-encoded (ApiKey <key>)
//
// The APM server exposes OTLP HTTP at <APM_SERVER_URL>/v1/traces.
// otlptracehttp appends /v1/traces automatically — only the base URL is needed.
//
// Example:
//
//	APM_SERVER_URL=http://apm-server:8200 APM_SECRET_TOKEN=my-token go run ./main/tracing/
func main() {
	ctx := context.Background()

	apmURL := getenv("APM_SERVER_URL", "http://localhost:8200")

	opts := []tracing.Option{
		tracing.WithServiceName("order-service"),
		tracing.WithServiceVersion("1.0.0"),
		tracing.WithEnvironment("development"),
		tracing.WithEndpoint(apmURL),
		tracing.WithInsecure(true), // set false when APM server uses TLS
	}

	if h := apmAuthHeader(); h != "" {
		opts = append(opts, tracing.WithHeaders(map[string]string{
			"Authorization": h,
		}))
	}

	t, err := tracing.NewTracer(opts...)
	if err != nil {
		log.Fatalf("failed to create tracer: %v", err)
	}

	tracing.SetGlobalTracer(t)

	defer func() {
		if err := t.Shutdown(ctx); err != nil {
			log.Printf("tracer shutdown error: %v", err)
		}
	}()

	if err := checkout(ctx, t); err != nil {
		log.Printf("checkout failed: %v", err)
	}

	fmt.Println("tracing example completed — check Elastic APM for the transaction")
}

// apmAuthHeader returns the Authorization header value.
// APM_SECRET_TOKEN takes precedence over APM_API_KEY.
func apmAuthHeader() string {
	if tok := os.Getenv("APM_SECRET_TOKEN"); tok != "" {
		return "Bearer " + tok
	}
	if key := os.Getenv("APM_API_KEY"); key != "" {
		return "ApiKey " + key
	}
	return ""
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// checkout simulates an order checkout flow, creating a parent span and
// delegating to child operations that each produce their own child span.
func checkout(ctx context.Context, t tracing.Tracer) error {
	ctx, span := t.Start(ctx, "orders.checkout")
	defer span.End()

	// Attach structured metadata as span attributes.
	span.SetAttribute("order.id", "ord-42")
	span.SetAttribute("order.item_count", 3)
	span.SetAttribute("order.payment_method", "credit-card")

	// Child span: validate the order.
	if err := validateOrder(ctx, t, "ord-42"); err != nil {
		span.RecordError(err)
		span.SetStatus(tracing.SpanStatusError, "order validation failed")
		return fmt.Errorf("validate: %w", err)
	}

	// Child span: process payment.
	if err := processPayment(ctx, t, "ord-42", 149.99); err != nil {
		span.RecordError(err)
		span.SetStatus(tracing.SpanStatusError, "payment processing failed")
		return fmt.Errorf("payment: %w", err)
	}

	span.SetStatus(tracing.SpanStatusOK, "")
	span.AddEvent("order.completed", attribute.String("order.id", "ord-42"))
	return nil
}

// validateOrder is a child operation that starts its own span derived from ctx.
func validateOrder(ctx context.Context, t tracing.Tracer, orderID string) error {
	ctx, span := t.Start(ctx, "orders.validate")
	defer span.End()

	span.SetAttribute("order.id", orderID)
	span.AddEvent("validation.started")

	// Simulate validation work.
	time.Sleep(20 * time.Millisecond)

	if orderID == "" {
		err := errors.New("order ID must not be empty")
		span.RecordError(err)
		span.SetStatus(tracing.SpanStatusError, err.Error())
		return err
	}

	span.AddEvent("validation.completed")
	span.AddEvent("order.validated", attribute.String("order.id", orderID))
	span.SetStatus(tracing.SpanStatusOK, "")
	return nil
}

// processPayment is a child operation that starts its own span derived from ctx.
func processPayment(ctx context.Context, t tracing.Tracer, orderID string, amount float64) error {
	_, span := t.Start(ctx, "orders.payment")
	defer span.End()

	span.SetAttribute("order.id", orderID)
	span.SetAttribute("payment.amount", amount)
	span.SetAttribute("payment.currency", "USD")
	span.AddEvent("payment.initiated")

	// Simulate payment gateway call.
	time.Sleep(35 * time.Millisecond)

	span.AddEvent("payment.authorised")
	span.SetStatus(tracing.SpanStatusOK, "")
	return nil
}
