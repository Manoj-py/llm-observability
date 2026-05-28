package handlers

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

func (h *Handler) ListProviders(w http.ResponseWriter, r *http.Request) {
	util.WriteJson(w, http.StatusOK, h.svc.ProvidersSvc())
}
