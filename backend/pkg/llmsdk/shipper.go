package llmsdk

import (
	"encoding/json"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
)

// Shipper receives inference logs. Implementations must be non-blocking and
// must never panic the caller — logging is best-effort and must not affect the
// chat request.
type Shipper interface {
	Ship(log InferenceLog)
	Close() error
}

// noopShipper discards logs. Used when instrumentation is disabled.
type noopShipper struct{}

func NewNoopShipper() Shipper      { return noopShipper{} }
func (noopShipper) Ship(InferenceLog) {}
func (noopShipper) Close() error   { return nil }

// loggerShipper writes each log as a structured line via slog. Handy for local
// development and demos before the ingestion service exists.
type loggerShipper struct{}

func NewLoggerShipper() Shipper { return loggerShipper{} }

func (loggerShipper) Ship(log InferenceLog) {
	b, err := json.Marshal(log)
	if err != nil {
		slogger.Error("llmsdk: marshal log: " + err.Error())
		return
	}
	slogger.Info("inference_log " + string(b))
}

func (loggerShipper) Close() error { return nil }

// multiShipper fans an inference log out to several shippers (e.g. log locally
// AND ship to ingestion).
type multiShipper struct {
	shippers []Shipper
}

func NewMultiShipper(shippers ...Shipper) Shipper {
	return &multiShipper{shippers: shippers}
}

func (m *multiShipper) Ship(log InferenceLog) {
	for _, s := range m.shippers {
		s.Ship(log)
	}
}

func (m *multiShipper) Close() error {
	var firstErr error
	for _, s := range m.shippers {
		if err := s.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
