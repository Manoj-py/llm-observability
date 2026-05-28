package handlers

import (
	"net/http"
	"strings"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		util.ErrorJson(w, util.ErrBadRequest)
		return
	}

	var req models.SendMessageReqModel
	if err := util.ReadJsonAndValidate(w, r, &req); err != nil {
		util.ErrorJson(w, util.ErrBadRequest)
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		util.ErrorJson(w, util.ErrValidation)
		return
	}
	req.ConversationID = id

	res, err := h.svc.SendMessageSvc(r.Context(), req)
	if err != nil {
		util.ErrorJson(w, err)
		return
	}
	util.WriteJson(w, http.StatusOK, res)
}
