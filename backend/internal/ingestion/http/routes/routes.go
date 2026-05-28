package routes

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/http/handlers"
	"github.com/go-chi/chi/v5"
)

func Routes(router *chi.Mux, handler handlers.Handler) http.Handler {
	router.Get("/health", handler.Health)

	router.Route("/v1", func(r chi.Router) {
		r.Post("/ingest", handler.Ingest)
	})

	return router
}
