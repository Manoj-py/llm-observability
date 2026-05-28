-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS obs;

-- One row per LLM inference, written by the ingestion worker after it consumes
-- a log event from Kafka. request_id is the SDK-generated idempotency key.
--
-- Design note: every column is NOT NULL with a default. The id links
-- (session/conversation/message) use the zero UUID when not applicable rather
-- than SQL NULL. This keeps the sqlc type overrides (uuid -> uuid.UUID,
-- text -> string) total, so generated structs use plain Go types with no NULL
-- scan edge cases. The tradeoff: "absent" is represented as a zero value, which
-- we filter out in queries/code where it matters.
CREATE TABLE IF NOT EXISTS obs.inference_logs (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id        TEXT NOT NULL UNIQUE,
  session_id        UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  conversation_id   UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  message_id        UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  provider          TEXT NOT NULL,
  model             TEXT NOT NULL,
  status            TEXT NOT NULL
                    CHECK (status IN ('success', 'error', 'cancelled', 'timeout')),
  error_message     TEXT NOT NULL DEFAULT '',
  latency_ms        INTEGER NOT NULL DEFAULT 0,
  ttft_ms           INTEGER NOT NULL DEFAULT 0,
  prompt_tokens     INTEGER NOT NULL DEFAULT 0,
  completion_tokens INTEGER NOT NULL DEFAULT 0,
  total_tokens      INTEGER NOT NULL DEFAULT 0,
  input_preview     TEXT NOT NULL DEFAULT '',
  output_preview    TEXT NOT NULL DEFAULT '',
  request_ts        TIMESTAMPTZ NOT NULL DEFAULT now(),
  response_ts       TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  raw_metadata      JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_logs_created        ON obs.inference_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_logs_conversation   ON obs.inference_logs (conversation_id);
CREATE INDEX IF NOT EXISTS idx_logs_provider_model ON obs.inference_logs (provider, model);
CREATE INDEX IF NOT EXISTS idx_logs_status         ON obs.inference_logs (status);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS obs.inference_logs;
DROP SCHEMA IF EXISTS obs;
-- +goose StatementEnd
