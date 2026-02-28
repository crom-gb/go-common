package message

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/segmentio/kafka-go"
)

// Balancer selects the partition a produced message is routed to.
type Balancer string

const (
	BalancerLeastBytes Balancer = "least-bytes"
	BalancerRoundRobin Balancer = "round-robin"
	BalancerHash       Balancer = "hash"
	BalancerCRC32      Balancer = "crc32"
)

// KafkaProducer is the interface for writing messages to Kafka.
type KafkaProducer interface {
	// WriteMessages writes one or more messages. Each message may carry its own
	// topic; the producer's default topic is used as a fallback.
	WriteMessages(ctx context.Context, msgs ...Message) error

	// Close flushes pending messages and releases transport resources.
	Close() error
}

// ProducerConfig holds the configuration for creating a Producer.
type ProducerConfig struct {
	// Brokers is the list of bootstrap broker addresses.
	Brokers []string
	// Topic is the default topic for messages that do not specify their own.
	Topic string
	// Balancer controls partition selection. Defaults to BalancerLeastBytes.
	Balancer Balancer
	// Logger is used for internal diagnostics. Defaults to slog.Default().
	Logger *slog.Logger
}

func (c *ProducerConfig) resolveBalancer() kafka.Balancer {
	switch c.Balancer {
	case BalancerRoundRobin:
		return &kafka.RoundRobin{}
	case BalancerHash:
		return &kafka.Hash{}
	case BalancerCRC32:
		return &kafka.CRC32Balancer{}
	default: // BalancerLeastBytes or ""
		return &kafka.LeastBytes{}
	}
}

// Producer implements KafkaProducer using segmentio/kafka-go.
type Producer struct {
	writer *kafka.Writer
	cfg    ProducerConfig
}

// NewProducer creates a new KafkaProducer with the given configuration.
func NewProducer(cfg ProducerConfig) KafkaProducer {
	writer := &kafka.Writer{
		Addr:     kafka.TCP(cfg.Brokers...),
		Topic:    cfg.Topic,
		Balancer: cfg.resolveBalancer(),
	}
	return &Producer{writer: writer, cfg: cfg}
}

// WriteMessages writes messages to Kafka. Per-message topics take precedence
// over the producer's default topic; an error is returned when neither is set.
func (p *Producer) WriteMessages(ctx context.Context, msgs ...Message) error {
	kafkaMsgs := make([]kafka.Message, len(msgs))
	for i, msg := range msgs {
		topic := msg.GetTopic()
		if topic == "" {
			topic = p.cfg.Topic
		}
		if topic == "" {
			return fmt.Errorf("message[%d]: no topic specified and producer has no default topic", i)
		}

		headers := make([]kafka.Header, len(msg.GetHeaders()))
		for j, h := range msg.GetHeaders() {
			headers[j] = kafka.Header{Key: h.Key, Value: h.Value}
		}

		kafkaMsgs[i] = kafka.Message{
			Topic:   topic,
			Key:     msg.GetKey(),
			Value:   msg.GetValue(),
			Headers: headers,
		}
	}
	return p.writer.WriteMessages(ctx, kafkaMsgs...)
}

// Close flushes pending messages and releases resources.
func (p *Producer) Close() error {
	return p.writer.Close()
}
