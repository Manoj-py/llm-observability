package service

import (
	"context"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

func (s *Service) CreateConversationSvc(ctx context.Context, req models.CreateConversationReqModel) (*models.CreateConversationResModel, error) {
	provider := req.Provider
	if provider == "" {
		provider = s.defaultProvider
	}
	model := s.modelFor(provider, req.Model)
	title := req.Title
	if title == "" {
		title = "New conversation"
	}

	conv, err := s.repo.CreateConversation(ctx, repository.CreateConversationParams{
		Title:    title,
		Provider: provider,
		Model:    model,
	})
	if err != nil {
		slogger.Error("create conversation: " + err.Error())
		return nil, util.ErrDatabase
	}

	return &models.CreateConversationResModel{Conversation: toConversation(conv)}, nil
}
