package worker

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/ingestion/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/pkg/kafka"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/redaction"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Publisher is the subset of the Kafka producer used for the DLQ.
type Publisher interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// Metrics records worker throughput (implemented by pkg/metrics.WorkerMetrics);
// declared here so the worker package doesn't depend on the metrics package.
type Metrics interface {
	RecordProcessed(status string)
	RecordDLQ()
}

// Processor consumes raw log events, redacts PII, and persists them. It is the
// single place where redaction and metadata extraction hook in.
type Processor struct {
	repo    repository.StoreI
	dlq     Publisher
	metrics Metrics
}

func NewProcessor(repo repository.StoreI, dlq Publisher, m Metrics) *Processor {
	return &Processor{repo: repo, dlq: dlq, metrics: m}
}

// Handle is the kafka.Handler. Contract:
//   - bad payload (unparseable / invalid)  -> route to DLQ, return nil (commit)
//   - duplicate (already persisted)        -> return nil (commit, idempotent)
//   - transient failure (e.g. DB down)     -> return error (no commit, redeliver)
func (p *Processor) Handle(ctx context.Context, key, value []byte) error {
	var ev models.LogEvent
	if err := json.Unmarshal(value, &ev); err != nil {
		p.toDLQ(ctx, key, value, "unmarshal: "+err.Error())
		return nil
	}
	if err := ev.Validate(); err != nil {
		p.toDLQ(ctx, key, value, "validation: "+err.Error())
		return nil
	}

	// Redact PII from previews before they are persisted.
	ev.InputPreview = redaction.Redact(ev.InputPreview)
	ev.OutputPreview = redaction.Redact(ev.OutputPreview)

	_, err := p.repo.InsertInferenceLog(ctx, toInsertParams(ev))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// ON CONFLICT DO NOTHING returned no row: already persisted.
			return nil
		}
		return err // transient; leave uncommitted for redelivery
	}

	p.metrics.RecordProcessed(ev.Status)
	slogger.Info("persisted inference log " + ev.RequestID + " (" + ev.Provider + "/" + ev.Status + ")")
	return nil
}

func (p *Processor) toDLQ(ctx context.Context, key, value []byte, reason string) {
	slogger.Warn("routing event to DLQ: " + reason)
	p.metrics.RecordDLQ()
	if err := p.dlq.Publish(ctx, kafka.TopicInferenceLogsDLQ, key, value); err != nil {
		slogger.Error("dlq publish failed: " + err.Error())
	}
}

func toInsertParams(ev models.LogEvent) repository.InsertInferenceLogParams {
	raw := []byte("{}")
	if ev.RawMetadata != nil {
		if b, err := json.Marshal(ev.RawMetadata); err == nil {
			raw = b
		}
	}
	return repository.InsertInferenceLogParams{
		RequestID:        ev.RequestID,
		SessionID:        parseUUID(ev.SessionID),
		ConversationID:   parseUUID(ev.ConversationID),
		MessageID:        parseUUID(ev.MessageID),
		Provider:         ev.Provider,
		Model:            ev.Model,
		Status:           ev.Status,
		ErrorMessage:     ev.ErrorMessage,
		LatencyMs:        int32(ev.LatencyMs),
		TtftMs:           int32(ev.TTFTMs),
		PromptTokens:     int32(ev.PromptTokens),
		CompletionTokens: int32(ev.CompletionTokens),
		TotalTokens:      int32(ev.TotalTokens),
		InputPreview:     ev.InputPreview,
		OutputPreview:    ev.OutputPreview,
		RequestTs:        tsOrNow(ev.RequestTs),
		ResponseTs:       tsOrNow(ev.ResponseTs),
		RawMetadata:      raw,
	}
}

// parseUUID returns the zero UUID for empty/invalid strings (the schema stores
// "absent" as the zero UUID rather than NULL).
func parseUUID(s string) uuid.UUID {
	if s == "" {
		return uuid.Nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}

func tsOrNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t
}
