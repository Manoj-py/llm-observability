package service

import (
	"context"
	"errors"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Service) GetConversationSvc(ctx context.Context, id uuid.UUID) (*models.GetConversationResModel, error) {
	conv, err := s.repo.GetConversation(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, util.ErrConversationNotFound
		}
		slogger.Error("get conversation: " + err.Error())
		return nil, util.ErrDatabase
	}

	msgs, err := s.repo.GetMessagesByConversation(ctx, id)
	if err != nil {
		slogger.Error("get messages: " + err.Error())
		return nil, util.ErrDatabase
	}

	out := make([]models.Message, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessage(m))
	}

	return &models.GetConversationResModel{
		Conversation: toConversation(conv),
		Messages:     out,
	}, nil
}
