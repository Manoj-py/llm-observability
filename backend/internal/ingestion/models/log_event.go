package models

import (
	"errors"
	"fmt"
	"time"
)

// LogEvent is the wire representation of an inference log. Its JSON shape is the
// contract with the SDK (llmsdk.InferenceLog); it is defined independently here
// so the ingestion service stays decoupled from the SDK package.
type LogEvent struct {
	RequestID        string         `json:"request_id"`
	SessionID        string         `json:"session_id"`
	ConversationID   string         `json:"conversation_id"`
	MessageID        string         `json:"message_id"`
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	Status           string         `json:"status"`
	ErrorMessage     string         `json:"error_message"`
	LatencyMs        int64          `json:"latency_ms"`
	TTFTMs           int64          `json:"ttft_ms"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	TotalTokens      int            `json:"total_tokens"`
	InputPreview     string         `json:"input_preview"`
	OutputPreview    string         `json:"output_preview"`
	RequestTs        time.Time      `json:"request_ts"`
	ResponseTs       time.Time      `json:"response_ts"`
	RawMetadata      map[string]any `json:"raw_metadata"`
}

// IngestBatch is the POST body accepted by /v1/ingest.
type IngestBatch struct {
	Logs []LogEvent `json:"logs"`
}

// Validate enforces the minimum a log must have to be persistable. Invalid
// events are rejected at the API (not produced) or DLQ'd by the worker.
func (e LogEvent) Validate() error {
	if e.RequestID == "" {
		return errors.New("request_id is required")
	}
	if e.Provider == "" {
		return errors.New("provider is required")
	}
	if e.Model == "" {
		return errors.New("model is required")
	}
	switch e.Status {
	case "success", "error", "cancelled", "timeout":
	default:
		return fmt.Errorf("invalid status: %q", e.Status)
	}
	return nil
}
