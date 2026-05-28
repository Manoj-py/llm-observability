package service

import (
	"strings"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
)

func toConversation(c repository.ChatConversation) models.Conversation {
	return models.Conversation{
		ID:        c.ID,
		Title:     c.Title,
		Status:    c.Status,
		Provider:  c.Provider,
		Model:     c.Model,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

func toMessage(m repository.ChatMessage) models.Message {
	return models.Message{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		Role:           m.Role,
		Content:        m.Content,
		Seq:            m.Seq,
		TokenCount:     m.TokenCount,
		CreatedAt:      m.CreatedAt,
	}
}

// buildContext converts stored messages (newest-first from the DB) into a
// chronological slice for the model, prepending the system prompt.
func buildContext(systemPrompt string, recent []repository.ChatMessage) []llmsdk.Message {
	out := make([]llmsdk.Message, 0, len(recent)+1)
	if systemPrompt != "" {
		out = append(out, llmsdk.Message{Role: llmsdk.RoleSystem, Content: systemPrompt})
	}
	for i := len(recent) - 1; i >= 0; i-- {
		out = append(out, llmsdk.Message{
			Role:    llmsdk.Role(recent[i].Role),
			Content: recent[i].Content,
		})
	}
	return out
}

// deriveTitle makes a short conversation title from the first user message.
func deriveTitle(content string) string {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\n", " "))
	const max = 60
	r := []rune(content)
	if len(r) > max {
		return strings.TrimSpace(string(r[:max])) + "…"
	}
	if content == "" {
		return "New conversation"
	}
	return content
}
