package message

import (
	"context"
	"time"

	"github.com/segmentio/kafka-go"
)

// --- Pull consumer (Consumer interface) ------------------------------------

// KafkaGoConsumer is a pull-based Consumer backed by segmentio/kafka-go.
// Suited for simple, manually-managed consume/commit workflows.
type KafkaGoConsumer struct {
	reader *kafka.Reader
	cfg    ConsumerConfig
}

// NewKafkaGoConsumer creates a pull-based Consumer.
// Offsets must be committed explicitly via CommitMessages.
func NewKafkaGoConsumer(cfg ConsumerConfig) Consumer {
	minBytes := cfg.MinBytes
	if minBytes == 0 {
		minBytes = 10e3 // 10 KB
	}
	maxBytes := cfg.MaxBytes
	if maxBytes == 0 {
		maxBytes = 10e6 // 10 MB
	}
	startOffset := cfg.StartOffset
	if startOffset == 0 {
		startOffset = kafka.FirstOffset
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     cfg.Brokers,
		Topic:       cfg.Topic,
		GroupID:     cfg.GroupID,
		MinBytes:    minBytes,
		MaxBytes:    maxBytes,
		StartOffset: startOffset,
		// Disable auto-commit; callers drive CommitMessages explicitly.
		CommitInterval: 0,
	})

	return &KafkaGoConsumer{reader: reader, cfg: cfg}
}

// ReadMessage blocks until the next message is available or ctx is cancelled.
func (c *KafkaGoConsumer) ReadMessage(ctx context.Context) (Message, error) {
	msg, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return nil, err
	}
	return wrapKafkaGoMessage(msg), nil
}

// CommitMessages commits the supplied message offsets.
func (c *KafkaGoConsumer) CommitMessages(ctx context.Context, msgs ...Message) error {
	raw := make([]kafka.Message, len(msgs))
	for i, msg := range msgs {
		raw[i] = kafka.Message{
			Topic:     msg.GetTopic(),
			Partition: msg.GetPartition(),
			Offset:    msg.GetOffset(),
		}
	}
	return c.reader.CommitMessages(ctx, raw...)
}

// Close releases underlying reader resources.
func (c *KafkaGoConsumer) Close() error {
	return c.reader.Close()
}

// --- Group consumer (GroupConsumer interface) ------------------------------

// KafkaGoGroupConsumer is a push-based GroupConsumer backed by
// segmentio/kafka-go. Offsets are committed only after all handlers succeed.
type KafkaGoGroupConsumer struct {
	reader     *kafka.Reader
	cfg        ConsumerConfig
	handlers   []Handler
	middleware []HandlerMiddleware
}

// NewKafkaGoGroupConsumer creates a push-based GroupConsumer.
func NewKafkaGoGroupConsumer(cfg ConsumerConfig) GroupConsumer {
	minBytes := cfg.MinBytes
	if minBytes == 0 {
		minBytes = 10e3
	}
	maxBytes := cfg.MaxBytes
	if maxBytes == 0 {
		maxBytes = 10e6
	}
	startOffset := cfg.StartOffset
	if startOffset == 0 {
		startOffset = kafka.FirstOffset
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     cfg.Brokers,
		Topic:       cfg.Topic,
		GroupID:     cfg.GroupID,
		MinBytes:    minBytes,
		MaxBytes:    maxBytes,
		StartOffset: startOffset,
	})

	return &KafkaGoGroupConsumer{
		reader:   reader,
		cfg:      cfg,
		handlers: make([]Handler, 0),
	}
}

// RegisterHandler appends a handler to the processing chain.
func (c *KafkaGoGroupConsumer) RegisterHandler(handler Handler) {
	c.handlers = append(c.handlers, handler)
}

// Use prepends middleware that wraps every handler call.
func (c *KafkaGoGroupConsumer) Use(mw ...HandlerMiddleware) {
	c.middleware = append(c.middleware, mw...)
}

// Start fetches messages in a loop, runs the handler chain, and commits
// the offset only when all handlers succeed. Errors are forwarded to OnError.
func (c *KafkaGoGroupConsumer) Start(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		raw, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.cfg.onError(ctx, nil, err)
			continue
		}

		msg := wrapKafkaGoMessage(raw)
		if err := c.runHandlers(ctx, msg); err != nil {
			c.cfg.onError(ctx, msg, err)
			continue
		}

		// Commit only after all handlers succeed.
		if err := c.reader.CommitMessages(ctx, raw); err != nil {
			c.cfg.onError(ctx, msg, err)
		}
	}
}

// Close releases the underlying reader resources.
func (c *KafkaGoGroupConsumer) Close() error {
	return c.reader.Close()
}

func (c *KafkaGoGroupConsumer) runHandlers(ctx context.Context, msg Message) error {
	for _, h := range c.handlers {
		if err := applyMiddleware(h, c.middleware)(ctx, msg); err != nil {
			return err
		}
	}
	return nil
}

// --- shared helpers --------------------------------------------------------

type kafkaGoMessage struct {
	key       []byte
	value     []byte
	topic     string
	partition int
	offset    int64
	headers   []Header
	time      time.Time
}

func wrapKafkaGoMessage(msg kafka.Message) Message {
	return &kafkaGoMessage{
		key:       msg.Key,
		value:     msg.Value,
		topic:     msg.Topic,
		partition: msg.Partition,
		offset:    msg.Offset,
		headers:   convertKafkaGoHeaders(msg.Headers),
		time:      msg.Time,
	}
}

func (m *kafkaGoMessage) GetKey() []byte       { return m.key }
func (m *kafkaGoMessage) GetValue() []byte     { return m.value }
func (m *kafkaGoMessage) GetTopic() string     { return m.topic }
func (m *kafkaGoMessage) GetPartition() int    { return m.partition }
func (m *kafkaGoMessage) GetOffset() int64     { return m.offset }
func (m *kafkaGoMessage) GetHeaders() []Header { return m.headers }
func (m *kafkaGoMessage) GetTime() time.Time   { return m.time }

func convertKafkaGoHeaders(headers []kafka.Header) []Header {
	out := make([]Header, len(headers))
	for i, h := range headers {
		out[i] = Header{Key: h.Key, Value: h.Value}
	}
	return out
}
