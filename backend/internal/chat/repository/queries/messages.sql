-- name: CreateMessage :one
-- seq is computed in-statement so callers don't have to; the UNIQUE
-- (conversation_id, seq) constraint guards against duplicate turns.
INSERT INTO chat.messages (conversation_id, role, content, seq, token_count)
VALUES (
  $1, $2, $3,
  (SELECT COALESCE(MAX(seq), 0) + 1 FROM chat.messages WHERE conversation_id = $1),
  $4
)
RETURNING *;

-- name: GetMessagesByConversation :many
SELECT * FROM chat.messages
WHERE conversation_id = $1
ORDER BY seq ASC;

-- name: GetRecentMessages :many
-- Newest N messages for building a short context window. Caller reverses to
-- chronological order before sending to the model.
SELECT * FROM chat.messages
WHERE conversation_id = $1
ORDER BY seq DESC
LIMIT $2;
