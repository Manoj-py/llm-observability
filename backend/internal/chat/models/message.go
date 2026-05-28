package models

import (
	"time"

	"github.com/google/uuid"
)

// Message is the API-facing view of a chat message.
type Message struct {
	ID             uuid.UUID `json:"id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	Role           string    `json:"role"`
	Content        string    `json:"content"`
	Seq            int32     `json:"seq"`
	TokenCount     int32     `json:"token_count"`
	CreatedAt      time.Time `json:"created_at"`
}

// Usage echoes token accounting back to the caller for the turn.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type SendMessageReqModel struct {
	ConversationID uuid.UUID `json:"-"` // taken from the URL path
	Content        string    `json:"content"`
}

type SendMessageResModel struct {
	Message Message `json:"message"`
	Usage   Usage   `json:"usage"`
}
