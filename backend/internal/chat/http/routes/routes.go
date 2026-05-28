package routes

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/http/handlers"
	"github.com/go-chi/chi/v5"
)

func Routes(router *chi.Mux, handler handlers.Handler) http.Handler {
	router.Get("/health", handler.Health)

	router.Route("/v1", func(r chi.Router) {
		r.Get("/providers", handler.ListProviders)
		r.Get("/conversations", handler.ListConversations)
		r.Post("/conversations", handler.CreateConversation)
		r.Get("/conversations/{id}", handler.GetConversation)
		r.Post("/conversations/{id}/messages", handler.SendMessage)
		r.Post("/conversations/{id}/stream", handler.StreamMessage)
		r.Post("/conversations/{id}/cancel", handler.CancelConversation)
	})

	return router
}
