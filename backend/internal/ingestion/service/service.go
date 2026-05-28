package service

import (
	"context"

	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/models"
)

// ServiceI is the ingestion-API business surface: validate a batch of log events
// and hand the valid ones to the event bus.
type ServiceI interface {
	IngestSvc(ctx context.Context, batch models.IngestBatch) (accepted int, rejected int, err error)
}

// Publisher is the subset of the Kafka producer the service needs (interface for
// testability).
type Publisher interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

type Service struct {
	producer Publisher
	topic    string
}

func NewService(producer Publisher, topic string) ServiceI {
	return &Service{producer: producer, topic: topic}
}
