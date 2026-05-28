package handlers

import (
	"net/http"

	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/models"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

// Ingest accepts a batch of inference logs, hands them to the service (which
// validates and produces to Kafka), and returns 202 quickly. The actual
// persistence happens asynchronously in the worker.
func (h *Handler) Ingest(w http.ResponseWriter, r *http.Request) {
	var batch models.IngestBatch
	if err := util.ReadJsonAndValidate(w, r, &batch); err != nil {
		util.ErrorJson(w, util.ErrBadRequest)
		return
	}

	accepted, rejected, err := h.svc.IngestSvc(r.Context(), batch)
	if err != nil {
		// Produce failure: 5xx so the SDK retries the batch.
		util.ErrorJson(w, util.ErrInternal)
		return
	}

	util.WriteJson(w, http.StatusAccepted, map[string]int{
		"accepted": accepted,
		"rejected": rejected,
	})
}
