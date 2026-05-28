package handlers

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/service"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

type Handler struct {
	svc service.ServiceI
}

func NewHandler(svc service.ServiceI) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	util.WriteJson(w, http.StatusOK, map[string]string{"service": "chat", "status": "ok"})
}
