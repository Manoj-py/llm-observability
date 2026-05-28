-- name: CreateConversation :one
INSERT INTO chat.conversations (title, provider, model)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetConversation :one
SELECT * FROM chat.conversations
WHERE id = $1;

-- name: ListConversations :many
SELECT * FROM chat.conversations
ORDER BY updated_at DESC
LIMIT $1 OFFSET $2;

-- name: UpdateConversationStatus :one
UPDATE chat.conversations
SET status = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateConversationTitle :exec
UPDATE chat.conversations
SET title = $2, updated_at = now()
WHERE id = $1;

-- name: TouchConversation :exec
UPDATE chat.conversations
SET updated_at = now()
WHERE id = $1;
