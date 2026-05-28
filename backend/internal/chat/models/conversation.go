package models

import (
	"time"

	"github.com/google/uuid"
)

// Conversation is the API-facing view of a conversation.
type Conversation struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Provider  string    `json:"provider"`
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateConversationReqModel struct {
	Title    string `json:"title"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type CreateConversationResModel struct {
	Conversation Conversation `json:"conversation"`
}

type ListConversationsReqModel struct {
	Limit  int32 `json:"limit"`
	Offset int32 `json:"offset"`
}

type ListConversationsResModel struct {
	Conversations []Conversation `json:"conversations"`
}

type GetConversationResModel struct {
	Conversation Conversation `json:"conversation"`
	Messages     []Message    `json:"messages"`
}

type CancelConversationResModel struct {
	Conversation Conversation `json:"conversation"`
}
