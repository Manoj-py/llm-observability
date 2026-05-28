package llmsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
)

// IngestBatch is the wire envelope POSTed to the ingestion service. Batching
// amortizes HTTP overhead under load.
type IngestBatch struct {
	Logs []InferenceLog `json:"logs"`
}

// httpShipper buffers logs in memory and flushes them to the ingestion endpoint
// from a background goroutine. Key properties:
//
//   - Ship never blocks: if the buffer is full the event is dropped (with a
//     warning) rather than slowing the chat path.
//   - Flushes on a size threshold or a time interval, whichever comes first.
//   - Retries a flush a few times with linear backoff, then drops the batch.
//
// This is "near real time, best effort" by design: chat availability is more
// important than guaranteed log delivery from the client side. (Durability is
// provided downstream by Kafka once the ingestion service receives a batch.)
type httpShipper struct {
	endpoint   string
	httpClient *http.Client

	buf      chan InferenceLog
	maxBatch int
	interval time.Duration
	retries  int

	wg   sync.WaitGroup
	done chan struct{}
	once sync.Once
}

// HTTPShipperOption configures the HTTP shipper.
type HTTPShipperOption func(*httpShipper)

func WithBufferSize(n int) HTTPShipperOption   { return func(s *httpShipper) { s.buf = make(chan InferenceLog, n) } }
func WithMaxBatch(n int) HTTPShipperOption     { return func(s *httpShipper) { s.maxBatch = n } }
func WithFlushInterval(d time.Duration) HTTPShipperOption {
	return func(s *httpShipper) { s.interval = d }
}

// NewHTTPShipper ships logs to {baseURL}/v1/ingest. baseURL is the ingestion
// service root (e.g. http://ingestion-api:8081).
func NewHTTPShipper(baseURL string, opts ...HTTPShipperOption) Shipper {
	s := &httpShipper{
		endpoint:   fmt.Sprintf("%s/v1/ingest", baseURL),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		buf:        make(chan InferenceLog, 1000),
		maxBatch:   50,
		interval:   time.Second,
		retries:    3,
		done:       make(chan struct{}),
	}
	for _, o := range opts {
		o(s)
	}
	s.wg.Add(1)
	go s.run()
	return s
}

func (s *httpShipper) Ship(log InferenceLog) {
	select {
	case s.buf <- log:
	default:
		// Buffer full: drop rather than block the caller.
		slogger.Warn("llmsdk: log buffer full, dropping inference log " + log.RequestID)
	}
}

func (s *httpShipper) Close() error {
	s.once.Do(func() { close(s.done) })
	s.wg.Wait()
	return nil
}

func (s *httpShipper) run() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	batch := make([]InferenceLog, 0, s.maxBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.send(batch)
		batch = batch[:0]
	}

	for {
		select {
		case log := <-s.buf:
			batch = append(batch, log)
			if len(batch) >= s.maxBatch {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-s.done:
			// Drain whatever is buffered, then flush and exit.
			for {
				select {
				case log := <-s.buf:
					batch = append(batch, log)
					if len(batch) >= s.maxBatch {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

func (s *httpShipper) send(batch []InferenceLog) {
	payload, err := json.Marshal(IngestBatch{Logs: batch})
	if err != nil {
		slogger.Error("llmsdk: marshal batch: " + err.Error())
		return
	}

	for attempt := 1; attempt <= s.retries; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")

		resp, err := s.httpClient.Do(req)
		if err == nil {
			resp.Body.Close()
			cancel()
			if resp.StatusCode < 300 {
				return
			}
			slogger.Warn(fmt.Sprintf("llmsdk: ingestion returned %d (attempt %d/%d)", resp.StatusCode, attempt, s.retries))
		} else {
			cancel()
			slogger.Warn(fmt.Sprintf("llmsdk: ship failed: %s (attempt %d/%d)", err.Error(), attempt, s.retries))
		}

		if attempt < s.retries {
			time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
		}
	}
	slogger.Error(fmt.Sprintf("llmsdk: dropping %d logs after %d failed attempts", len(batch), s.retries))
}
