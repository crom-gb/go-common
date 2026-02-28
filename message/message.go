package message

import (
	"errors"
	"time"
)

// ErrNotSupported is returned by interface methods that are not applicable to
// a particular backend (e.g. ReadMessage on a consumer-group-based consumer).
var ErrNotSupported = errors.New("message: operation not supported by this backend")

// Message is a read-only view of a Kafka record.
type Message interface {
	// GetKey returns the message key.
	GetKey() []byte
	// GetValue returns the message payload.
	GetValue() []byte
	// GetTopic returns the topic the message belongs to.
	GetTopic() string
	// GetPartition returns the partition the message was read from.
	GetPartition() int
	// GetOffset returns the message offset within its partition.
	GetOffset() int64
	// GetHeaders returns the message headers.
	GetHeaders() []Header
	// GetTime returns the broker-assigned or producer timestamp.
	GetTime() time.Time
}

// Header is a key-value metadata pair attached to a message.
type Header struct {
	Key   string
	Value []byte
}

// RawMessage is a concrete, mutable implementation of Message that producers
// and tests can construct directly without implementing the full interface.
type RawMessage struct {
	Key       []byte
	Value     []byte
	Topic     string
	Partition int
	Offset    int64
	Headers   []Header
	Time      time.Time
}

func (m *RawMessage) GetKey() []byte       { return m.Key }
func (m *RawMessage) GetValue() []byte     { return m.Value }
func (m *RawMessage) GetTopic() string     { return m.Topic }
func (m *RawMessage) GetPartition() int    { return m.Partition }
func (m *RawMessage) GetOffset() int64     { return m.Offset }
func (m *RawMessage) GetHeaders() []Header { return m.Headers }
func (m *RawMessage) GetTime() time.Time   { return m.Time }
