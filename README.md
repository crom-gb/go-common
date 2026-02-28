# go-common

A shared Go module providing common interfaces and implementations used across the organization's services. It promotes code reuse and consistency by offering production-ready abstractions for caching, messaging, databases, tracing, and more.

## Requirements

- Go 1.25.5+

## Installation

```bash
go get go-common
```

## Packages

### `cache`

A `Cache` interface for key-value stores with TTL support, backed by a Redis implementation.

```go
import "go-common/cache"

cfg := cache.Config{
    Addr:     "localhost:6379",
    Password: "",
    DB:       0,
    PoolSize: 10,
}
c, err := cache.NewRedis(cfg)

c.Set(ctx, "key", []byte("value"), 5*time.Minute)
val, err := c.Get(ctx, "key")
```

**Interface methods:** `Get`, `Set`, `Delete`, `Exists`, `GetWithTTL`, `Expire`, `Clear`, `Close`

---

### `database`

A `NoSQLDatabase` interface for document databases, backed by a MongoDB implementation.

```go
import "go-common/database"

cfg := database.Config{
    URI:          "mongodb://localhost:27017",
    DatabaseName: "mydb",
}
db, err := database.NewMongo(cfg)
db.Open(ctx)

col := db.Collection("users")
```

**Interface methods:** `Open`, `Collection`, `Ping`, `Disconnect`

---

### `message`

Kafka messaging abstractions with two consumer models and a producer, implemented via `kafka-go` and `sarama`.

#### Producer

```go
import "go-common/message"

p, err := message.NewKafkaGoProducer(message.ProducerConfig{Brokers: []string{"localhost:9092"}})
p.WriteMessages(ctx, message.MessageData{Topic: "events", Value: []byte("hello")})
```

#### Pull-based Consumer

```go
c, err := message.NewKafkaGoConsumer(message.ConsumerConfig{
    Brokers: []string{"localhost:9092"},
    Topic:   "events",
    GroupID: "my-group",
})
msg, err := c.ReadMessage(ctx)
c.CommitMessages(ctx, msg)
```

#### Push-based Group Consumer

```go
gc, err := message.NewKafkaGoGroupConsumer(cfg)
gc.Use(myMiddleware)
gc.RegisterHandler(func(ctx context.Context, msg message.Message) error {
    // process msg
    return nil
})
gc.Run(ctx)
```

---

### `tracing`

OpenTelemetry-based distributed tracing with an OTLP HTTP exporter.

```go
import "go-common/tracing"

provider, err := tracing.NewProvider(tracing.Options{
    ServiceName: "my-service",
    Endpoint:    "http://localhost:4318",
})
defer provider.Shutdown(ctx)

ctx, span := tracing.GlobalTracer().Start(ctx, "operation-name")
defer span.End()

span.SetAttribute("key", "value")
span.RecordError(err)
```

---

### `middlewares`

gRPC server interceptors with built-in OpenTelemetry tracing support.

```go
import (
    "go-common/middlewares"
    "google.golang.org/grpc"
)

server := grpc.NewServer(
    grpc.UnaryInterceptor(middlewares.UnaryServerInterceptor()),
)
```

The interceptor automatically:
- Extracts incoming trace context from gRPC metadata (W3C TraceContext / B3)
- Creates a child span for each RPC call
- Attaches standard RPC semantic-convention attributes (`rpc.system`, `rpc.service`, `rpc.method`)
- Records errors and sets span status

---

### `error`

A structured `AppError` type with a typed error code.

```go
import goerror "go-common/error"

err := &goerror.AppError{
    Code:    goerror.CodeNotFound,
    Message: "user not found",
    Err:     originalErr,
}
```

---

### `utility`

Struct copying helpers built on top of `jinzhu/copier`.

```go
import "go-common/utility"

// Copy by matching field names
err := utility.CopyByName(&dst, &src)

// Copy by matching struct tag values
err := utility.CopyByTag(&src, &dst, "db")
```

---

### `algo`

Low-level data structures and cache-sizing strategies.

| Type | Description |
|---|---|
| `Queue[T]` | Generic ring-buffer queue |
| `CapacityController` | Interface for adaptive cache resizing |
| `DefaultCapacityController` | Grow-by-2x / shrink-on-memory-pressure implementation |

```go
import "go-common/algo"

ctrl := algo.DefaultCapacityController{
    LoadFactor:   0.9,
    GrowFactor:   2.0,
    ShrinkFactor: 0.5,
    MemThreshold: 0.85,
}
```

## Dependencies

| Dependency | Purpose |
|---|---|
| `go.opentelemetry.io/otel` | Distributed tracing (OpenTelemetry) |
| `github.com/redis/go-redis/v9` | Redis cache backend |
| `go.mongodb.org/mongo-driver/v2` | MongoDB backend |
| `github.com/segmentio/kafka-go` | Kafka consumer/producer |
| `github.com/IBM/sarama` | Kafka consumer/producer (alternative) |
| `google.golang.org/grpc` | gRPC middleware |
| `github.com/jinzhu/copier` | Struct copying utility |
