package httprouters

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
	"github.com/go-chi/render"
)

// NewChiDefaultRouter builds the shared middleware stack.
//
// Two deliberate differences from the reference repo, both because this app
// streams SSE:
//   - no middleware.Compress: gzip buffers the response and breaks token-by-token
//     flushing.
//   - no middleware.Timeout: a global write timeout would kill long-lived streams;
//     per-request deadlines are applied in handlers/SDK via context instead.
func (r *Router) NewChiDefaultRouter() *chi.Mux {
	mux := chi.NewRouter()
	mux.Use(middleware.RequestID)
	mux.Use(middleware.RealIP)
	mux.Use(middleware.Recoverer)
	mux.Use(httprate.LimitByIP(100, 1*time.Second))
	mux.Use(middleware.CleanPath)
	mux.Use(middleware.StripSlashes)
	mux.Use(middleware.GetHead)
	mux.Use(r.middleware.LoggerMiddleware)
	mux.Use(middleware.Heartbeat("/ping"))
	mux.Use(render.SetContentType(render.ContentTypeJSON))
	mux.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "Last-Event-ID"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	return mux
}
