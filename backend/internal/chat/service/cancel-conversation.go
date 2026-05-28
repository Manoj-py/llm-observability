package service

import (
	"context"
	"errors"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CancelConversationSvc marks a conversation cancelled. New messages are then
// rejected (see SendMessageSvc). In-flight generation cancellation is added with
// streaming in Phase 5.
func (s *Service) CancelConversationSvc(ctx context.Context, id uuid.UUID) (*models.CancelConversationResModel, error) {
	conv, err := s.repo.UpdateConversationStatus(ctx, repository.UpdateConversationStatusParams{
		ID:     id,
		Status: "cancelled",
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, util.ErrConversationNotFound
		}
		slogger.Error("cancel conversation: " + err.Error())
		return nil, util.ErrDatabase
	}
	return &models.CancelConversationResModel{Conversation: toConversation(conv)}, nil
}
