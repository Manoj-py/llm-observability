package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Manoj-py/llm-observability/backend/internal/chat/models"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// StreamMessage streams the assistant reply over Server-Sent Events. Cancelling
// the request (client closes the connection / aborts the fetch) cancels the
// request context, which aborts the upstream LLM call and is logged as
// "cancelled" by the SDK.
//
// SSE events:
//
//	event: delta  data: {"content": "..."}
//	event: done   data: {message, usage}
//	event: error  data: {"error": "..."}
func (h *Handler) StreamMessage(w http.ResponseWriter, r *http.Request) {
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

	flusher, ok := w.(http.Flusher)
	if !ok {
		util.ErrorJson(w, util.ErrInternal)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // disable proxy buffering
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	send := func(event string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}

	onToken := func(delta string) {
		send("delta", map[string]string{"content": delta})
	}

	res, err := h.svc.StreamMessageSvc(r.Context(), req, onToken)
	if err != nil {
		// Client cancelled / disconnected: the connection is gone, nothing to send.
		if errors.Is(err, context.Canceled) || r.Context().Err() != nil {
			return
		}
		send("error", map[string]string{"error": err.Error()})
		return
	}
	send("done", res)
}
