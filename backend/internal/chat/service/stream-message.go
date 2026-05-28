package service

import (
	"context"
	"errors"
	"time"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// StreamMessageSvc is the streaming counterpart of SendMessageSvc. It invokes
// onToken for each delta as it arrives. The assistant message is persisted at
// the end — including partial output when the client cancels mid-stream, so a
// resumed conversation shows what was generated. On cancellation it returns
// context.Canceled so the handler can stop quietly.
func (s *Service) StreamMessageSvc(ctx context.Context, req models.SendMessageReqModel, onToken func(string)) (*models.SendMessageResModel, error) {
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

	userMsg, err := s.repo.CreateMessage(ctx, repository.CreateMessageParams{
		ConversationID: conv.ID,
		Role:           string(llmsdk.RoleUser),
		Content:        req.Content,
	})
	if err != nil {
		slogger.Error("persist user message: " + err.Error())
		return nil, util.ErrDatabase
	}

	recent, err := s.repo.GetRecentMessages(ctx, repository.GetRecentMessagesParams{
		ConversationID: conv.ID,
		Limit:          int32(s.contextWindow),
	})
	if err != nil {
		slogger.Error("load context: " + err.Error())
		return nil, util.ErrDatabase
	}

	resp, streamErr := client.ChatStream(ctx, llmsdk.ChatRequest{
		Model:          model,
		Messages:       buildContext(s.systemPrompt, recent),
		SessionID:      conv.ID.String(),
		ConversationID: conv.ID.String(),
	}, onToken)

	content, completion := "", 0
	if resp != nil {
		content, completion = resp.Content, resp.Usage.CompletionTokens
	}

	if streamErr != nil {
		if errors.Is(streamErr, context.Canceled) || errors.Is(streamErr, context.DeadlineExceeded) {
			// Client cancelled: persist whatever was generated (fresh context, the
			// request one is dead) and signal cancellation to the handler.
			s.persistAssistant(conv.ID, content, completion)
			return nil, streamErr
		}
		slogger.Error("provider stream: " + streamErr.Error())
		return nil, util.ErrProviderFailed
	}

	asst, err := s.repo.CreateMessage(ctx, repository.CreateMessageParams{
		ConversationID: conv.ID,
		Role:           string(llmsdk.RoleAssistant),
		Content:        content,
		TokenCount:     int32(completion),
	})
	if err != nil {
		slogger.Error("persist assistant message: " + err.Error())
		return nil, util.ErrDatabase
	}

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
		Message: toMessage(asst),
		Usage: models.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}, nil
}

// persistAssistant stores a (possibly partial) assistant message using a fresh
// context, since this runs after the request context was cancelled.
func (s *Service) persistAssistant(convID uuid.UUID, content string, completion int) {
	if content == "" {
		return
	}
	bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.repo.CreateMessage(bg, repository.CreateMessageParams{
		ConversationID: convID,
		Role:           string(llmsdk.RoleAssistant),
		Content:        content,
		TokenCount:     int32(completion),
	}); err != nil {
		slogger.Warn("persist partial assistant: " + err.Error())
		return
	}
	_ = s.repo.TouchConversation(bg, convID)
}
