package service

import (
	"context"
	"encoding/json"

	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/models"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
)

// IngestSvc validates each event and produces the valid ones to Kafka, keyed by
// request_id (so a request's events stay on one partition, in order). Invalid
// events are dropped and counted rather than failing the whole batch. A produce
// failure is returned so the caller can respond 5xx and the SDK can retry.
func (s *Service) IngestSvc(ctx context.Context, batch models.IngestBatch) (int, int, error) {
	var accepted, rejected int

	for _, ev := range batch.Logs {
		if err := ev.Validate(); err != nil {
			slogger.Warn("ingest: rejecting event: " + err.Error())
			rejected++
			continue
		}

		payload, err := json.Marshal(ev)
		if err != nil {
			slogger.Warn("ingest: marshal event: " + err.Error())
			rejected++
			continue
		}

		if err := s.producer.Publish(ctx, s.topic, []byte(ev.RequestID), payload); err != nil {
			slogger.Error("ingest: produce failed: " + err.Error())
			return accepted, rejected, err
		}
		accepted++
	}

	return accepted, rejected, nil
}
