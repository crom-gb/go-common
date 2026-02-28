# Tracing Example — Elastic APM

This example demonstrates how to use the `go-common/tracing` package to send OpenTelemetry traces to an **Elastic APM** server using OTLP HTTP.

## Prerequisites

An Elastic APM server reachable at `http://localhost:8200` (default).  
Start one locally with Docker Compose (full Elastic Stack):

```bash
docker run -d --name apm-server \
  -p 8200:8200 \
  docker.elastic.co/apm/apm-server:8.13.0 \
  --strict.perms=false
```

Or follow the [Elastic APM Quick Start](https://www.elastic.co/guide/en/apm/guide/current/apm-quick-start.html) to spin up Elasticsearch + Kibana + APM Server together.

## Configuration

| Environment variable | Default                 | Description                                         |
|----------------------|-------------------------|-----------------------------------------------------|
| `APM_SERVER_URL`     | `http://localhost:8200` | Base URL of the APM server                          |
| `APM_SECRET_TOKEN`   | _(empty)_               | Secret-token auth — sets `Authorization: Bearer …` |
| `APM_API_KEY`        | _(empty)_               | API-key auth — sets `Authorization: ApiKey …`       |

`APM_SECRET_TOKEN` takes precedence over `APM_API_KEY` when both are set.

## Running the Example

```bash
# No auth, local APM server (default)
go run ./main/tracing/

# Custom APM server URL with secret token
APM_SERVER_URL=http://apm-server.internal:8200 \
  APM_SECRET_TOKEN=my-secret-token \
  go run ./main/tracing/

# API key auth
APM_API_KEY=base64encodedkey== go run ./main/tracing/
```

You should see:

```
tracing example completed — check Elastic APM for the transaction
```

## Viewing the Trace in Kibana

1. Open Kibana → **Observability → APM**
2. Select the service **`order-service`**
3. Click any transaction to view the full trace waterfall with child spans, attributes, and events

## What It Does

1. **Creates a tracer** configured with service name `order-service`, version `1.0.0`, and environment `development`
2. **Starts a root span** `orders.checkout` with attributes for order ID, item count, and payment method
3. **Creates a child span** `orders.validate` that simulates order validation (20 ms)
4. **Creates a child span** `orders.payment` that simulates a payment gateway call (35 ms)
5. **Records errors and events** on spans using OTel semantic conventions
6. **Flushes and shuts down** the tracer so all spans are exported before exit

## Key Patterns

```go
// Start a root span
ctx, span := tracer.Start(ctx, "orders.checkout")
defer span.End()

// Attach structured metadata
span.SetAttribute("order.id", "ord-42")

// Record an error and set span status
span.RecordError(err)
span.SetStatus(tracing.SpanStatusError, "checkout failed")

// Child spans inherit trace context from ctx automatically
ctx, child := tracer.Start(ctx, "orders.validate")
defer child.End()
```

- Always `defer span.End()` immediately after `tracer.Start()`
- Use `defer tracer.Shutdown(ctx)` in `main()` to ensure spans are flushed on exit
- Attach attributes with `span.SetAttribute(key, value)` for structured metadata
- Record errors with `span.RecordError(err)` and mark status with `span.SetStatus()`
