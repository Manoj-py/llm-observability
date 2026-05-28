// Package metrics provides Prometheus instrumentation for the services.
//
// InferenceMetrics implements llmsdk.Shipper, so it plugs into the SDK's
// existing fan-out: every Chat/ChatStream call is recorded here in addition to
// being shipped to ingestion. That is what powers the latency / throughput /
// errors dashboards.
package metrics

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewRegistry returns a registry preloaded with Go runtime + process collectors.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return reg
}

// Handler serves the registry in Prometheus text format.
func Handler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}

// InferenceMetrics records per-inference Prometheus metrics.
type InferenceMetrics struct {
	requests *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	ttft     *prometheus.HistogramVec
	tokens   *prometheus.CounterVec
}

func NewInferenceMetrics(reg prometheus.Registerer) *InferenceMetrics {
	im := &InferenceMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llm_inference_requests_total",
			Help: "LLM inference requests by provider, model, and terminal status.",
		}, []string{"provider", "model", "status"}),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "llm_inference_latency_seconds",
			Help:    "End-to-end LLM inference latency in seconds.",
			Buckets: []float64{0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32},
		}, []string{"provider", "model", "status"}),
		ttft: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "llm_inference_ttft_seconds",
			Help:    "Time to first token (streaming) in seconds.",
			Buckets: []float64{0.1, 0.25, 0.5, 1, 2, 4, 8, 16},
		}, []string{"provider", "model"}),
		tokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llm_inference_tokens_total",
			Help: "Tokens consumed by provider, model, and type (prompt/completion).",
		}, []string{"provider", "model", "type"}),
	}
	reg.MustRegister(im.requests, im.latency, im.ttft, im.tokens)
	return im
}

// Ship implements llmsdk.Shipper.
func (m *InferenceMetrics) Ship(log llmsdk.InferenceLog) {
	m.requests.WithLabelValues(log.Provider, log.Model, log.Status).Inc()
	m.latency.WithLabelValues(log.Provider, log.Model, log.Status).Observe(float64(log.LatencyMs) / 1000)
	if log.TTFTMs > 0 {
		m.ttft.WithLabelValues(log.Provider, log.Model).Observe(float64(log.TTFTMs) / 1000)
	}
	if log.PromptTokens > 0 {
		m.tokens.WithLabelValues(log.Provider, log.Model, "prompt").Add(float64(log.PromptTokens))
	}
	if log.CompletionTokens > 0 {
		m.tokens.WithLabelValues(log.Provider, log.Model, "completion").Add(float64(log.CompletionTokens))
	}
}

func (m *InferenceMetrics) Close() error { return nil }

// WorkerMetrics records ingestion-worker throughput.
type WorkerMetrics struct {
	processed *prometheus.CounterVec
	dlq       prometheus.Counter
}

func NewWorkerMetrics(reg prometheus.Registerer) *WorkerMetrics {
	wm := &WorkerMetrics{
		processed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ingestion_logs_processed_total",
			Help: "Inference logs persisted by the worker, by status.",
		}, []string{"status"}),
		dlq: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ingestion_dlq_total",
			Help: "Events routed to the dead-letter queue.",
		}),
	}
	reg.MustRegister(wm.processed, wm.dlq)
	return wm
}

func (m *WorkerMetrics) RecordProcessed(status string) { m.processed.WithLabelValues(status).Inc() }
func (m *WorkerMetrics) RecordDLQ()                     { m.dlq.Inc() }
