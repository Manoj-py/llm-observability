package handlers

import (
	"net/http"
	"strconv"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) CreateConversation(w http.ResponseWriter, r *http.Request) {
	var req models.CreateConversationReqModel
	// Body is optional for create; ignore decode errors and use defaults.
	_ = util.ReadJsonAndValidate(w, r, &req)

	res, err := h.svc.CreateConversationSvc(r.Context(), req)
	if err != nil {
		util.ErrorJson(w, err)
		return
	}
	util.WriteJson(w, http.StatusCreated, res)
}

func (h *Handler) ListConversations(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	res, err := h.svc.ListConversationsSvc(r.Context(), models.ListConversationsReqModel{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		util.ErrorJson(w, err)
		return
	}
	util.WriteJson(w, http.StatusOK, res)
}

func (h *Handler) GetConversation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		util.ErrorJson(w, util.ErrBadRequest)
		return
	}
	res, err := h.svc.GetConversationSvc(r.Context(), id)
	if err != nil {
		util.ErrorJson(w, err)
		return
	}
	util.WriteJson(w, http.StatusOK, res)
}

func (h *Handler) CancelConversation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		util.ErrorJson(w, util.ErrBadRequest)
		return
	}
	res, err := h.svc.CancelConversationSvc(r.Context(), id)
	if err != nil {
		util.ErrorJson(w, err)
		return
	}
	slogger.Info("conversation cancelled: " + id.String())
	util.WriteJson(w, http.StatusOK, res)
}
