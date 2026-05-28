-- name: InsertInferenceLog :one
-- Idempotent on request_id: a replayed Kafka message is a no-op (returns no
-- row), which the worker treats as "already processed".
INSERT INTO obs.inference_logs (
  request_id, session_id, conversation_id, message_id,
  provider, model, status, error_message,
  latency_ms, ttft_ms, prompt_tokens, completion_tokens, total_tokens,
  input_preview, output_preview, request_ts, response_ts, raw_metadata
) VALUES (
  $1, $2, $3, $4,
  $5, $6, $7, $8,
  $9, $10, $11, $12, $13,
  $14, $15, $16, $17, $18
)
ON CONFLICT (request_id) DO NOTHING
RETURNING *;

-- name: GetInferenceLogByRequestID :one
SELECT * FROM obs.inference_logs
WHERE request_id = $1;

-- name: ListInferenceLogs :many
SELECT * FROM obs.inference_logs
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListInferenceLogsByConversation :many
SELECT * FROM obs.inference_logs
WHERE conversation_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;
