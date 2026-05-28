package middlewares

import "net/http"

// MiddlewareInterface exposes app-level middlewares. Unlike the reference repo
// this app has no auth, so there is no CookieMiddleware; request logging is the
// one custom middleware we carry.
type MiddlewareInterface interface {
	LoggerMiddleware(next http.Handler) http.Handler
}

type MiddlewareStruct struct {
}

func NewMiddleware() MiddlewareInterface {
	return &MiddlewareStruct{}
}
