package service

import (
	"context"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

func (s *Service) ListConversationsSvc(ctx context.Context, req models.ListConversationsReqModel) (*models.ListConversationsResModel, error) {
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := s.repo.ListConversations(ctx, repository.ListConversationsParams{
		Limit:  limit,
		Offset: req.Offset,
	})
	if err != nil {
		slogger.Error("list conversations: " + err.Error())
		return nil, util.ErrDatabase
	}

	out := make([]models.Conversation, 0, len(rows))
	for _, c := range rows {
		out = append(out, toConversation(c))
	}
	return &models.ListConversationsResModel{Conversations: out}, nil
}
