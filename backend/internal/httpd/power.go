package httpd

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/daemonmeta"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// mountPower registers POST /power, the desktop's report that the Mac went to
// sleep or woke up. Like /shutdown it is a loopback-only control route (gated by
// localControlRequest, blocked on the LAN listener), so a browser or a remote
// client cannot make the daemon believe the machine slept.
//
//	{"state":"suspend","at":"<RFC 3339, optional>"}
//	{"state":"resume","suspendedAt":"<RFC 3339, optional>"}
//
// The resume form carries the suspend time so a missed suspend notice still
// records the whole sleep.
func mountPower(r chi.Router, deps ControlDeps) {
	if deps.PowerChanged == nil {
		return
	}
	r.Post("/power", func(w http.ResponseWriter, req *http.Request) {
		if !localControlRequest(req) {
			envelope.WriteJSON(w, http.StatusForbidden, map[string]any{
				"status":  "forbidden",
				"service": daemonmeta.ServiceName,
			})
			return
		}
		var in struct {
			State       string `json:"state"`
			At          string `json:"at"`
			SuspendedAt string `json:"suspendedAt"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1024)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
			envelope.WriteAPIError(w, req, http.StatusBadRequest, "bad_request", "INVALID_JSON", "Invalid power request", nil)
			return
		}
		suspended := in.State == "suspend"
		if !suspended && in.State != "resume" {
			envelope.WriteAPIError(w, req, http.StatusBadRequest, "bad_request", "INVALID_POWER_STATE", "state must be suspend or resume", nil)
			return
		}
		raw := in.At
		if !suspended {
			raw = in.SuspendedAt
		}
		var at time.Time
		if raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				envelope.WriteAPIError(w, req, http.StatusBadRequest, "bad_request", "INVALID_POWER_TIME", "time must be RFC 3339", nil)
				return
			}
			at = parsed
		}
		if err := deps.PowerChanged(req.Context(), suspended, at); err != nil {
			envelope.WriteAPIError(w, req, http.StatusInternalServerError, "internal", "POWER_CHANGE_FAILED", "Could not record the power change", nil)
			return
		}
		envelope.WriteJSON(w, http.StatusAccepted, map[string]any{"status": "accepted", "service": daemonmeta.ServiceName})
	})
}
