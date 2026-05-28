# Architecture Notes

> Living document. Sections deepen as phases land; the four required topics
> (ingestion flow, logging strategy, scaling, failure handling) are tracked here
> from the start.

## System overview

Two products share one monorepo:

1. **Chat product** — a Next.js UI talking to a Go `chat` service that calls an
   LLM through the in-repo `llmsdk`.
2. **Observability product** — the `llmsdk` instruments every inference and ships
   a log event to the `ingestion-api`, which produces to **Kafka**; the
   `ingestion-worker` consumes, redacts PII, extracts metadata, and persists to
   Postgres. Prometheus + Grafana visualize latency / throughput / errors.

```
Next.js web ──HTTP/SSE──► chat (Go) ──uses──► llmsdk ──► Gemini / Groq
                              │                  │
                       writes messages           │ async, non-blocking log event
                       (sync) to Postgres        ▼
                                          ingestion-api (Go) ──produce──► Kafka
                                                                            │
                                                                         consume
                                                                            ▼
                                          Postgres ◄──persist── ingestion-worker (Go)
                                                                  (redact, extract)
        Prometheus ──scrape /metrics──► (all services) ──► Grafana dashboards
```

## Ingestion flow

1. `llmsdk` wraps an LLM call. It records start time + a `request_id`, then on
   completion (or error/cancel) builds a log event with model, provider,
   latency, TTFT, token usage, status, and truncated input/output previews.
2. The event is dropped into an in-memory buffer and shipped asynchronously by a
   background goroutine — the chat response never waits on logging.
3. `ingestion-api` validates the payload and produces it to the
   `inference.logs.raw` Kafka topic, returning `202 Accepted` immediately.
4. `ingestion-worker` (a Kafka consumer group) consumes events, redacts PII in
   previews, extracts/derives metadata, and writes to `obs.inference_logs`.
   Writes are idempotent on `request_id`; poison messages go to
   `inference.logs.dlq`.

## Logging strategy

- **Non-blocking & buffered.** Logging is fire-and-forget from the request path;
  a full buffer drops oldest events rather than slowing or breaking chat.
- **At-least-once + idempotent.** Kafka may redeliver; the unique `request_id`
  makes re-inserts no-ops.
- **Two write paths on purpose.** Chat messages are written synchronously by the
  chat service (instant, consistent for the user); inference logs flow through
  the async Kafka pipeline (decoupled, spike-tolerant).
- **Structured JSON logs** across all services via slog.

## Scaling considerations

- All Go services are **stateless** → scale horizontally behind a load balancer.
- Kafka **decouples** producers from the worker; add worker replicas in the same
  consumer group to raise throughput.
- Postgres: index on `created_at` for time-series reads; partition
  `obs.inference_logs` by time and/or move analytics to ClickHouse/Timescale at
  larger scale; read replicas for dashboard queries.
- Batching log shipments reduces write amplification.

## Failure handling assumptions

- **Ingestion down** → SDK buffers and retries with backoff; chat is unaffected.
- **Worker down** → events persist in Kafka and are processed on recovery.
- **Poison payloads** → routed to a DLQ instead of blocking the partition.
- **Provider failure / timeout / user cancel** → recorded as a terminal
  `status` on the inference log; chat returns a graceful error.
- **Postgres blip** → connector retries on startup; worker retries/parks the
  event.
