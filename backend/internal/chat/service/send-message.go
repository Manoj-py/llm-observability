package service

import (
	"context"
	"errors"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/jackc/pgx/v5"
)

// SendMessageSvc is the core chat turn: persist the user message, build a short
// context window, call the (instrumented) LLM, then persist the assistant reply.
// The SDK emits the inference log as a side effect of the Chat call.
func (s *Service) SendMessageSvc(ctx context.Context, req models.SendMessageReqModel) (*models.SendMessageResModel, error) {
	conv, err := s.repo.GetConversation(ctx, req.ConversationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, util.ErrConversationNotFound
		}
		slogger.Error("get conversation: " + err.Error())
		return nil, util.ErrDatabase
	}
	if conv.Status != "active" {
		return nil, util.ErrConversationCancelled
	}

	client := s.clientFor(conv.Provider)
	if client == nil {
		return nil, util.ErrProviderUnavailable
	}
	model := conv.Model
	if model == "" {
		model = s.defaultModel
	}

	// 1) Persist the user's message first so it is durable and counted in context.
	userMsg, err := s.repo.CreateMessage(ctx, repository.CreateMessageParams{
		ConversationID: conv.ID,
		Role:           string(llmsdk.RoleUser),
		Content:        req.Content,
		TokenCount:     0,
	})
	if err != nil {
		slogger.Error("persist user message: " + err.Error())
		return nil, util.ErrDatabase
	}

	// 2) Build the short context window (includes the message just stored).
	recent, err := s.repo.GetRecentMessages(ctx, repository.GetRecentMessagesParams{
		ConversationID: conv.ID,
		Limit:          int32(s.contextWindow),
	})
	if err != nil {
		slogger.Error("load context: " + err.Error())
		return nil, util.ErrDatabase
	}

	// 3) Call the model (instrumented: latency/tokens/status are logged by the SDK).
	resp, err := client.Chat(ctx, llmsdk.ChatRequest{
		Model:          model,
		Messages:       buildContext(s.systemPrompt, recent),
		SessionID:      conv.ID.String(),
		ConversationID: conv.ID.String(),
	})
	if err != nil {
		slogger.Error("provider chat: " + err.Error())
		return nil, util.ErrProviderFailed
	}

	// 4) Persist the assistant reply.
	asstMsg, err := s.repo.CreateMessage(ctx, repository.CreateMessageParams{
		ConversationID: conv.ID,
		Role:           string(llmsdk.RoleAssistant),
		Content:        resp.Content,
		TokenCount:     int32(resp.Usage.CompletionTokens),
	})
	if err != nil {
		slogger.Error("persist assistant message: " + err.Error())
		return nil, util.ErrDatabase
	}

	// 5) On the first turn, title the conversation from the user's message;
	// otherwise just bump updated_at so it sorts to the top of the list.
	if userMsg.Seq == 1 {
		if err := s.repo.UpdateConversationTitle(ctx, repository.UpdateConversationTitleParams{
			ID:    conv.ID,
			Title: deriveTitle(req.Content),
		}); err != nil {
			slogger.Warn("update title: " + err.Error())
		}
	} else {
		_ = s.repo.TouchConversation(ctx, conv.ID)
	}

	return &models.SendMessageResModel{
		Message: toMessage(asstMsg),
		Usage: models.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}, nil
}
