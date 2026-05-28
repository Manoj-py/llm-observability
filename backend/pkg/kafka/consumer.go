package kafka

import (
	"context"
	"time"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	kafkago "github.com/segmentio/kafka-go"
)

// Handler processes one message's key/value. Returning an error means the
// message is NOT committed and will be redelivered; returning nil commits it.
// The handler is expected to route un-processable (poison) payloads to a DLQ
// itself and return nil so a single bad message can't block a partition.
type Handler func(ctx context.Context, key, value []byte) error

// Consumer reads from a topic as part of a consumer group.
type Consumer struct {
	r *kafkago.Reader
}

func NewConsumer(brokers []string, groupID, topic string) *Consumer {
	return &Consumer{
		r: kafkago.NewReader(kafkago.ReaderConfig{
			Brokers: brokers,
			GroupID: groupID,
			Topic:   topic,
			// For a group with no committed offset, start at the earliest message
			// so logs produced before/while the worker is (re)starting aren't lost.
			StartOffset: kafkago.FirstOffset,
			MinBytes:    1,
			MaxBytes:    10 << 20, // 10MB
			MaxWait:     time.Second,
		}),
	}
}

// Run consumes until ctx is cancelled. Offsets are committed only after the
// handler succeeds (at-least-once); combined with idempotent writes downstream,
// redelivery is harmless.
func (c *Consumer) Run(ctx context.Context, handler Handler) error {
	for {
		msg, err := c.r.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slogger.Error("kafka fetch: " + err.Error())
			continue
		}

		if err := handler(ctx, msg.Key, msg.Value); err != nil {
			// Leave uncommitted; it will be redelivered on the next run/rebalance.
			slogger.Error("kafka handler error (will redeliver): " + err.Error())
			continue
		}

		if err := c.r.CommitMessages(ctx, msg); err != nil {
			slogger.Error("kafka commit: " + err.Error())
		}
	}
}

func (c *Consumer) Close() error { return c.r.Close() }
