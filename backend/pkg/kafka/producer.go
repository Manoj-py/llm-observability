package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
)

// Producer publishes messages to Kafka. One Producer can write to multiple
// topics (topic is set per message).
type Producer struct {
	w *kafkago.Writer
}

func NewProducer(brokers []string) *Producer {
	return &Producer{
		w: &kafkago.Writer{
			Addr:                   kafkago.TCP(brokers...),
			Balancer:               &kafkago.LeastBytes{},
			RequiredAcks:           kafkago.RequireAll, // durability: wait for all in-sync replicas
			AllowAutoTopicCreation: true,
		},
	}
}

// Publish writes a single keyed message to topic. The key controls partitioning
// (we key by request_id so a request's events stay ordered on one partition).
func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	return p.w.WriteMessages(ctx, kafkago.Message{
		Topic: topic,
		Key:   key,
		Value: value,
	})
}

func (p *Producer) Close() error { return p.w.Close() }
