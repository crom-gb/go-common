package message

import (
	"context"
	"log/slog"
)

// Handler processes a single Kafka message and returns an error on failure.
type Handler func(ctx context.Context, msg Message) error

// HandlerMiddleware wraps a Handler to add cross-cutting behaviour such as
// tracing, metrics or retry logic.
//
//	traced := func(next message.Handler) message.Handler {
//	    return func(ctx context.Context, msg message.Message) error {
//	        // start span …
//	        return next(ctx, msg)
//	    }
//	}
type HandlerMiddleware func(Handler) Handler

// ErrorHandler is called whenever a read error or a handler error occurs
// inside a consumer loop. The loop continues after the callback returns.
type ErrorHandler func(ctx context.Context, msg Message, err error)

// Consumer is a pull-based Kafka consumer. Callers fetch messages explicitly
// and control offset commits themselves.
type Consumer interface {
	// ReadMessage blocks until the next message is available or ctx is cancelled.
	ReadMessage(ctx context.Context) (Message, error)

	// CommitMessages commits the offsets of the supplied messages.
	CommitMessages(ctx context.Context, msgs ...Message) error

	// Close releases the underlying transport resources.
	Close() error
}

// GroupConsumer is a push-based Kafka consumer backed by a consumer group.
// Registered handlers are invoked in order for each message.
type GroupConsumer interface {
	// RegisterHandler appends handler to the ordered processing chain.
	RegisterHandler(handler Handler)

	// Use prepends middleware (applied left-to-right) around every handler.
	Use(mw ...HandlerMiddleware)

	// Start begins the consume loop and blocks until ctx is cancelled or an
	// unrecoverable error occurs.
	Start(ctx context.Context) error

	// Close releases the underlying transport resources.
	Close() error
}

// ConsumerConfig holds common configuration for Consumer and GroupConsumer.
type ConsumerConfig struct {
	// Brokers is the list of bootstrap broker addresses.
	Brokers []string
	// Topic is the topic to consume.
	Topic string
	// GroupID is the consumer-group identifier. Required for GroupConsumer.
	GroupID string
	// MinBytes is the minimum fetch size (kafka-go only). Defaults to 10 KB.
	MinBytes int
	// MaxBytes is the maximum fetch size (kafka-go only). Defaults to 10 MB.
	MaxBytes int
	// StartOffset controls where to start when no committed offset exists.
	// Use FirstOffset (default) or LastOffset.
	StartOffset int64
	// OnError is called on read or handler errors. If nil, errors are logged
	// at WARN level using Logger.
	OnError ErrorHandler
	// Logger is used for internal diagnostics. Defaults to slog.Default().
	Logger *slog.Logger
}

// FirstOffset and LastOffset let callers configure start positions without
// importing the underlying driver.
const (
	FirstOffset int64 = -2
	LastOffset  int64 = -1
)

func (c *ConsumerConfig) logger() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return slog.Default()
}

func (c *ConsumerConfig) onError(ctx context.Context, msg Message, err error) {
	if c.OnError != nil {
		c.OnError(ctx, msg, err)
		return
	}
	c.logger().WarnContext(ctx, "message consumer error", "err", err)
}

// applyMiddleware wraps h with the given middleware chain (left-to-right).
func applyMiddleware(h Handler, mw []HandlerMiddleware) Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}
