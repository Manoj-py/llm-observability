package service

import (
	"context"
	"sort"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	"github.com/google/uuid"
)

// ServiceI is the chat business-logic surface.
type ServiceI interface {
	CreateConversationSvc(ctx context.Context, req models.CreateConversationReqModel) (*models.CreateConversationResModel, error)
	SendMessageSvc(ctx context.Context, req models.SendMessageReqModel) (*models.SendMessageResModel, error)
	StreamMessageSvc(ctx context.Context, req models.SendMessageReqModel, onToken func(string)) (*models.SendMessageResModel, error)
	ListConversationsSvc(ctx context.Context, req models.ListConversationsReqModel) (*models.ListConversationsResModel, error)
	GetConversationSvc(ctx context.Context, id uuid.UUID) (*models.GetConversationResModel, error)
	CancelConversationSvc(ctx context.Context, id uuid.UUID) (*models.CancelConversationResModel, error)
	ProvidersSvc() *models.ProvidersResModel
}

// Service wires the chat repository to one or more instrumented LLM clients.
// clients is keyed by provider name ("gemini", "groq", …) so a conversation can
// pin a provider; providerModels holds each provider's default model.
type Service struct {
	repo            repository.StoreI
	clients         map[string]*llmsdk.Client
	defaultProvider string
	defaultModel    string
	providerModels  map[string]string // provider -> default model
	contextWindow   int               // max recent messages sent to the model
	systemPrompt    string            // prepended to every request
}

const defaultSystemPrompt = "You are a helpful, concise assistant."

func NewService(
	repo repository.StoreI,
	clients map[string]*llmsdk.Client,
	defaultProvider, defaultModel string,
	providerModels map[string]string,
	contextWindow int,
) ServiceI {
	if contextWindow <= 0 {
		contextWindow = 20
	}
	return &Service{
		repo:            repo,
		clients:         clients,
		defaultProvider: defaultProvider,
		defaultModel:    defaultModel,
		providerModels:  providerModels,
		contextWindow:   contextWindow,
		systemPrompt:    defaultSystemPrompt,
	}
}

// clientFor resolves the instrumented client for a provider, falling back to the
// default provider.
func (s *Service) clientFor(provider string) *llmsdk.Client {
	if c, ok := s.clients[provider]; ok {
		return c
	}
	return s.clients[s.defaultProvider]
}

// modelFor resolves the model for a conversation: an explicit model wins, else
// the provider's default, else the global default.
func (s *Service) modelFor(provider, convModel string) string {
	if convModel != "" {
		return convModel
	}
	if m := s.providerModels[provider]; m != "" {
		return m
	}
	return s.defaultModel
}

// ProvidersSvc lists the configured providers and their default models so the UI
// can offer a provider picker.
func (s *Service) ProvidersSvc() *models.ProvidersResModel {
	out := make([]models.ProviderInfo, 0, len(s.providerModels))
	for name, model := range s.providerModels {
		out = append(out, models.ProviderInfo{
			Name:    name,
			Model:   model,
			Default: name == s.defaultProvider,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return &models.ProvidersResModel{Providers: out}
}
