package httprouters

import (
	"github.com/Manoj-py/llm-observability/backend/pkg/middlewares"
	"github.com/go-chi/chi/v5"
)

type RouterI interface {
	NewChiDefaultRouter() *chi.Mux
}

type Router struct {
	middleware middlewares.MiddlewareInterface
}

func NewRouter(middleware middlewares.MiddlewareInterface) RouterI {
	return &Router{
		middleware: middleware,
	}
}
