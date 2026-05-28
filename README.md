# llm-observability

A lightweight **inference logging & ingestion system** for an LLM application: a
multi-turn streaming chatbot plus an end-to-end observability pipeline that
captures metadata for **every** model call and stores it for analysis and
dashboards (think a mini LangSmith / Helicone).

A **monorepo**: Go backend services + a Next.js frontend + deployment manifests,
sharing one repo and one developer workflow.

> Status: ✅ all phases complete. Verified live against Google Gemini and Groq,
> end-to-end through Docker Compose and on a Kubernetes (kind) cluster.

## Contents
- [Architecture overview](#architecture-overview)
- [Repository structure](#repository-structure)
- [Tech stack](#tech-stack)
- [Setup](#setup) — Docker Compose (one command), local dev, Kubernetes
- [Feature tour](#feature-tour)
- [Schema design](#schema-design)
- [Tradeoffs](#tradeoffs)
- [What I'd improve with more time](#what-id-improve-with-more-time)
- [Demo](#demo)

## Architecture overview

```
Next.js web ──HTTP/SSE──► chat (Go) ──uses──► llmsdk ──► Gemini / Groq
                              │                  │
                       writes messages           │ async, non-blocking log event
                       (sync) to Postgres        ▼
                                          ingestion-api (Go) ──produce──► Kafka
                                                                            │ consume
                                                                            ▼
                                          Postgres ◄──persist── ingestion-worker (Go)
                                                                 (redact PII, extract)
        Prometheus ──scrape /metrics──► (all services) ──► Grafana dashboards
```

The defining idea: **the LLM call path and the logging path are decoupled.** The
SDK never blocks the user's response on logging — it captures metadata, records
Prometheus metrics synchronously, and ships the log asynchronously. The ingestion
API validates and produces to Kafka; a separate worker redacts PII, extracts
metadata, and persists idempotently. Chat stays fast and available even if
logging/ingestion is degraded.

- **chat** — multi-turn chat API, short context window, SSE streaming, cancel.
- **llmsdk** — in-repo SDK wrapping LLM calls; captures model, provider, latency,
  TTFT, token usage, timestamps, status (success/error/cancelled/timeout),
  session/conversation IDs, and truncated in/out previews. Pluggable `Provider`
  (native Gemini + OpenAI-compatible) and pluggable `Shipper` (logger / HTTP /
  Prometheus / multi).
- **ingestion-api** — validates batches, produces to Kafka, returns `202`.
- **ingestion-worker** — Kafka consumer group; redacts PII, persists to Postgres
  idempotently; routes poison messages to a DLQ.
- **Postgres** — `chat` schema (conversations, messages) + `obs` schema
  (inference_logs).
- **Kafka (KRaft)** — event backbone decoupling logging from the chat path.
- **Prometheus + Grafana** — latency / throughput / errors dashboards.

Deeper notes: [`docs/architecture.md`](docs/architecture.md) (ingestion flow,
logging strategy, scaling, failure handling).

## Repository structure

```
llm-observability/
├── apps/web/                 # Next.js frontend (chat UI, SSE, provider picker)
├── backend/                  # Go module: github.com/Manoj-py/llm-observability/backend
│   ├── cmd/{chat,ingestion-api,ingestion-worker,sdk-demo}/
│   ├── config/               # env-driven Config (shared by all binaries)
│   ├── internal/{chat,ingestion}/   # http / models / service / repository (sqlc + goose)
│   ├── pkg/                  # logger, environment, http-router, middlewares, util,
│   │                         #   sql-connectors, httpserver, llmsdk, kafka, metrics, redaction
│   └── sqlc.yaml
├── deploy/
│   ├── k8s/                  # kustomize manifests (namespace, services, configs, job)
│   ├── prometheus/           # scrape config
│   ├── grafana/              # datasource + dashboard provisioning + dashboard JSON
│   └── migrate.Dockerfile    # one-shot goose migrator image
├── docs/architecture.md
├── docker-compose.yml        # one-command local stack
└── Makefile
```

The backend follows a clean, interface-driven layering
(`handler → service → repository`) with **chi** routing, **sqlc** type-safe
queries, **goose** migrations, and **pgx/v5** — conventions carried from the
reference repo.

## Tech stack

| Layer | Choice |
|---|---|
| Backend | Go 1.25, chi, pgx/v5, sqlc, goose |
| Frontend | Next.js 14 (App Router), React 18, Tailwind 3 |
| Datastore | PostgreSQL 16 |
| Event bus | Apache Kafka (KRaft mode), `segmentio/kafka-go` |
| Metrics | Prometheus + Grafana |
| LLM providers | Google Gemini (native REST) + Groq (OpenAI-compatible) |
| Packaging | Docker + Docker Compose, Kubernetes (kustomize) |

## Setup

### Prerequisites
Docker + Compose. For local (non-Docker) dev: Go 1.25+, Node 20+, `sqlc`, `goose`.

Free API keys (either or both):
- **Gemini** — https://aistudio.google.com/apikey
- **Groq** — https://console.groq.com/keys

> Note on Gemini free tier: model availability varies by project. This repo
> defaults to `gemini-3-flash-preview` (a thinking model — its `total_tokens`
> include reasoning tokens, captured as `thoughts_tokens` in `raw_metadata`).

### Option A — one command (Docker Compose)

```bash
cp .env.example .env          # add GEMINI_API_KEY and/or GROQ_API_KEY
make up                       # builds images; starts the whole stack
```

Then open:
- **Chat UI** → http://localhost:3000
- **Grafana** → http://localhost:3001 ("LLM Observability" dashboard; admin/admin)
- **Prometheus** → http://localhost:9090
- Chat API → http://localhost:8080, ingestion-api → :8081, worker metrics → :8082

Tear down: `make down`.

### Option B — local dev (host)

```bash
docker compose up -d postgres kafka      # infra only
cp .env.example .env                      # localhost URLs; add provider key(s)
make migrate-up                           # apply chat + obs schemas
# in separate terminals:
go -C backend run ./cmd/ingestion-api
go -C backend run ./cmd/ingestion-worker
go -C backend run ./cmd/chat
npm --prefix apps/web install && CHAT_API_URL=http://localhost:8080 npm --prefix apps/web run dev
```

Quick SDK sanity check (no services needed): `go -C backend run ./cmd/sdk-demo`.

### Option C — Kubernetes (self-hosted, e.g. kind)

```bash
kind create cluster --name llmobs
# build + load the 5 images
for s in chat ingestion-api ingestion-worker; do
  docker build -t "llm-observability/$s:latest" --build-arg SERVICE="$s" backend
done
docker build -t llm-observability/migrate:latest -f deploy/migrate.Dockerfile backend
docker build -t llm-observability/web:latest apps/web
for i in chat ingestion-api ingestion-worker migrate web; do
  kind load docker-image "llm-observability/$i:latest" --name llmobs
done
# provider keys + deploy
cp deploy/k8s/secrets.env.example deploy/k8s/secrets.env   # fill in keys
kubectl kustomize --load-restrictor=LoadRestrictionsNone deploy/k8s | kubectl apply -f -
kubectl -n llm-observability get pods
kubectl -n llm-observability port-forward svc/web 3000:3000   # then open localhost:3000
```

Verified on kind: all 8 service pods `Running`, migrate Job `Complete`, live
chat through both providers in-cluster.

### Common tasks
```bash
make help          # list targets
make sqlc          # regenerate DB code after editing queries
make migrate-up    # / make migrate-down
make build test vet
```

## Feature tour

| Capability | Where |
|---|---|
| Multi-turn chat, short context window | `internal/chat/service` (last-N messages + system prompt) |
| **Streaming (SSE)** + **TTFT** capture | `POST /v1/conversations/{id}/stream`; `llmsdk.Client.ChatStream` |
| **Cancel** generation | client `AbortController` → request ctx cancel → upstream abort → logged `status=cancelled` |
| Cancel / list / resume conversations | UI sidebar + `/v1/conversations*` endpoints |
| **Multi-provider** | `llmsdk` `Provider` interface: native Gemini + OpenAI-compatible (Groq); `/v1/providers` + UI picker |
| **PII redaction** | `pkg/redaction`, applied in the worker before persistence |
| **Event-based ingestion** | SDK → ingestion-api → **Kafka** → worker → Postgres; idempotent + DLQ |
| **Dashboards** | Prometheus metrics from every service → Grafana (latency p50/p95, throughput, errors, TTFT, tokens) |
| One-command setup | `make up` (Docker Compose) |
| Kubernetes | `deploy/k8s` (kustomize) |

## Schema design

Two schemas in one Postgres instance, each owned by one service (separate goose
histories `goose_chat` / `goose_obs`):

**`chat.conversations`** — the listable/resumable/cancellable unit. `status ∈
{active, cancelled, archived}`; pins `provider` + `model`.

**`chat.messages`** — one row per turn, ordered by `seq` (unique per
conversation, so retried writes can't duplicate a turn), with `role`, `content`,
`token_count`.

**`obs.inference_logs`** — one row per model call. `request_id` is **unique**
(the idempotency key). Indexed on `created_at` (time-series), `conversation_id`,
`(provider, model)`, and `status`. Holds latency, TTFT, prompt/completion/total
tokens, status, error, truncated in/out previews, and a `raw_metadata` JSONB for
provider-specific extras (e.g. `thoughts_tokens`, `finish_reason`).

**Key decision — no NULLs in `obs`.** Every column is `NOT NULL` with a default;
absent id-links use the zero UUID rather than SQL `NULL`. This keeps the sqlc
type overrides (`uuid→uuid.UUID`, `text→string`) total, so generated structs use
plain Go types with no NULL-scan edge cases. Tradeoff: "absent" is a zero value,
filtered in code where it matters.

## Tradeoffs

- **Two write paths (deliberate).** Chat messages are written **synchronously**
  by the chat service (your message and the reply must be instant and consistent,
  survive refresh). Inference logs flow through the **async** Kafka pipeline
  (decoupled, spike-tolerant). The cost is two code paths; the benefit is the
  right consistency/latency model for each.
- **Client-side log shipping is best-effort.** The SDK buffers and drops (with a
  warning) rather than block chat if ingestion is down. Durability begins once
  Kafka accepts a batch. Chat availability > guaranteed client-side delivery.
- **At-least-once + idempotent.** Kafka may redeliver; the unique `request_id`
  makes re-inserts no-ops, so we never lose or double-count a log.
- **Kafka over a lighter bus.** Heavier to run than NATS/Redis Streams, chosen
  for the industry-standard event-streaming story; KRaft mode avoids Zookeeper.
- **Shared Postgres, two schemas.** Simpler ops now; schema boundaries make
  splitting into separate databases later straightforward.
- **PII redaction at the worker** (centralized, before persistence). A stricter
  setup would also redact in the SDK so PII never leaves the app boundary.
- **SDK lives in `pkg/llmsdk`** (in-module) rather than a separate repo/module —
  pragmatic for one codebase; would be split out to publish independently.

## What I'd improve with more time

- Publish `llmsdk` as its own Go module; add a retry/delay topic in front of the
  DLQ instead of leaving transient failures uncommitted.
- Move high-cardinality analytics to ClickHouse/Timescale and partition
  `obs.inference_logs` by time; add read replicas for dashboards.
- A schema registry / versioned envelope for log events.
- Auth + multi-tenancy (per-user conversations, API keys).
- Message-level log linking (currently linked by conversation), cost estimation
  per model, and sampling for very high volume.
- More tests: service-layer tests with mockery mocks, an e2e harness, and a
  Grafana-rendered screenshot in CI.

## Demo

Bring the stack up (`make up`) and:
1. Open the **chat UI** (localhost:3000) — start a chat, watch tokens **stream**,
   hit **Stop** mid-generation, switch **provider** (gemini/groq), **cancel** a
   conversation, **resume** one from the sidebar.
2. Open **Grafana** (localhost:3001) → "LLM Observability" — watch latency,
   throughput, errors, and tokens update as you chat.
3. Inspect stored logs: `make psql` style query on `obs.inference_logs` shows
   redacted previews and full metadata.

A scripted API walkthrough is in [`scripts/demo.sh`](scripts/demo.sh).
