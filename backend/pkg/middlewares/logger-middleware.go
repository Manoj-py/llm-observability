package middlewares

import (
	"fmt"
	"net/http"
	"time"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/go-chi/chi/v5/middleware"
)

func (m *MiddlewareStruct) LoggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldSkipLogging(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		t1 := time.Now()
		defer func() {
			message := fmt.Sprintf("%s %s://%s%s %s-%d %dB in %s for (%s)",
				r.Method, scheme, r.Host, r.RequestURI, r.Proto,
				ww.Status(), ww.BytesWritten(), time.Since(t1), r.Context().Value(middleware.RequestIDKey),
			)
			slogger.Info(message)
		}()
		next.ServeHTTP(ww, r)
	})
}

func shouldSkipLogging(path string) bool {
	switch path {
	case "/ping", "/health", "/metrics", "/ready":
		return true
	default:
		return false
	}
}
