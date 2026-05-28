-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS chat;

-- A conversation is the unit a user can list, resume, and cancel.
CREATE TABLE IF NOT EXISTS chat.conversations (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  title      TEXT NOT NULL DEFAULT 'New conversation',
  status     TEXT NOT NULL DEFAULT 'active'
             CHECK (status IN ('active', 'cancelled', 'archived')),
  provider   TEXT NOT NULL DEFAULT '',
  model      TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  metadata   JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- One row per chat turn. `seq` gives a stable in-conversation ordering and is
-- unique per conversation so retried writes can't duplicate a turn.
CREATE TABLE IF NOT EXISTS chat.messages (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  conversation_id UUID NOT NULL REFERENCES chat.conversations(id) ON DELETE CASCADE,
  role            TEXT NOT NULL CHECK (role IN ('system', 'user', 'assistant')),
  content         TEXT NOT NULL,
  seq             INTEGER NOT NULL,
  token_count     INTEGER NOT NULL DEFAULT 0,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (conversation_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_messages_conversation ON chat.messages (conversation_id, seq);
CREATE INDEX IF NOT EXISTS idx_conversations_updated ON chat.conversations (updated_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS chat.messages;
DROP TABLE IF EXISTS chat.conversations;
DROP SCHEMA IF EXISTS chat;
-- +goose StatementEnd
