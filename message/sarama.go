package message

import (
	"context"
	"fmt"
	"time"

	"github.com/IBM/sarama"
)

// SaramaGroupConsumer implements GroupConsumer using IBM/sarama consumer groups.
type SaramaGroupConsumer struct {
	consumerGroup sarama.ConsumerGroup
	topic         string
	cfg           ConsumerConfig
	handlers      []Handler
	middleware    []HandlerMiddleware
}

// NewSaramaGroupConsumer creates a new GroupConsumer backed by sarama.
func NewSaramaGroupConsumer(cfg ConsumerConfig) (*SaramaGroupConsumer, error) {
	sc := sarama.NewConfig()
	sc.Version = sarama.V3_0_0_0
	sc.Consumer.Return.Errors = true
	sc.Consumer.Offsets.Initial = sarama.OffsetOldest
	if cfg.StartOffset == LastOffset {
		sc.Consumer.Offsets.Initial = sarama.OffsetNewest
	}
	// Use the non-deprecated constant instead of NewBalanceStrategyRoundRobin().
	sc.Consumer.Group.Rebalance.GroupStrategies = []sarama.BalanceStrategy{
		sarama.BalanceStrategyRoundRobin,
	}

	cg, err := sarama.NewConsumerGroup(cfg.Brokers, cfg.GroupID, sc)
	if err != nil {
		return nil, fmt.Errorf("message: create sarama consumer group: %w", err)
	}

	return &SaramaGroupConsumer{
		consumerGroup: cg,
		topic:         cfg.Topic,
		cfg:           cfg,
		handlers:      make([]Handler, 0),
	}, nil
}

// RegisterHandler appends a handler to the processing chain.
func (c *SaramaGroupConsumer) RegisterHandler(handler Handler) {
	c.handlers = append(c.handlers, handler)
}

// Use prepends middleware that wraps every handler call.
func (c *SaramaGroupConsumer) Use(mw ...HandlerMiddleware) {
	c.middleware = append(c.middleware, mw...)
}

// Start begins the consume loop and blocks until ctx is cancelled or an
// unrecoverable session error is encountered.
func (c *SaramaGroupConsumer) Start(ctx context.Context) error {
	h := &saramaGroupHandler{
		handlers:   c.handlers,
		middleware: c.middleware,
		cfg:        &c.cfg,
	}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err := c.consumerGroup.Consume(ctx, []string{c.topic}, h); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("message: sarama consume session: %w", err)
		}
	}
}

// Close closes the underlying consumer group.
func (c *SaramaGroupConsumer) Close() error {
	return c.consumerGroup.Close()
}

// --- saramaGroupHandler implements sarama.ConsumerGroupHandler ---------------

type saramaGroupHandler struct {
	handlers   []Handler
	middleware []HandlerMiddleware
	cfg        *ConsumerConfig
}

func (h *saramaGroupHandler) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (h *saramaGroupHandler) Cleanup(sarama.ConsumerGroupSession) error { return nil }

func (h *saramaGroupHandler) ConsumeClaim(
	session sarama.ConsumerGroupSession,
	claim sarama.ConsumerGroupClaim,
) error {
	// Use session.Context() so handler cancellation tracks the session lifetime.
	ctx := session.Context()

	for {
		select {
		case raw, ok := <-claim.Messages():
			if !ok {
				return nil
			}

			msg := &saramaMessage{raw: raw}
			allOK := true

			for _, handler := range h.handlers {
				if err := applyMiddleware(handler, h.middleware)(ctx, msg); err != nil {
					h.cfg.onError(ctx, msg, err)
					allOK = false
					break // stop chain on first failure
				}
			}

			// Mark offset only when every handler succeeded to avoid silent
			// message loss on handler failure.
			if allOK {
				session.MarkMessage(raw, "")
			}

		case <-ctx.Done():
			return nil
		}
	}
}

// --- saramaMessage wraps sarama.ConsumerMessage ----------------------------

type saramaMessage struct {
	raw *sarama.ConsumerMessage
}

func (m *saramaMessage) GetKey() []byte     { return m.raw.Key }
func (m *saramaMessage) GetValue() []byte   { return m.raw.Value }
func (m *saramaMessage) GetTopic() string   { return m.raw.Topic }
func (m *saramaMessage) GetPartition() int  { return int(m.raw.Partition) }
func (m *saramaMessage) GetOffset() int64   { return m.raw.Offset }
func (m *saramaMessage) GetTime() time.Time { return m.raw.Timestamp }

func (m *saramaMessage) GetHeaders() []Header {
	out := make([]Header, len(m.raw.Headers))
	for i, rh := range m.raw.Headers {
		out[i] = Header{Key: string(rh.Key), Value: rh.Value}
	}
	return out
}
