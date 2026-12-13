package controllers

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// DeliveredPromptLog serves the prompts Delegient delivered to a session.
type DeliveredPromptLog interface {
	ListDeliveredPrompts(ctx context.Context, id domain.SessionID) ([]domain.DeliveredPrompt, error)
}

// DeliveredPromptResponse is one prompt delivered to a session's agent.
type DeliveredPromptResponse struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role" enum:"system,task,correction" description:"system is the standing instructions Delegient composed, task the first task, correction any later message."`
	Origin    string    `json:"origin" enum:",delegient,orchestrator,reviewer,person,automation" description:"Who caused the prompt; empty when it is not known."`
	Text      string    `json:"text" description:"The exact text delivered."`
	CreatedAt time.Time `json:"createdAt"`
	// ReviewRound is set only on a reviewer's correction delivered with its round.
	ReviewRound *int `json:"reviewRound,omitempty" minimum:"1" description:"The round of the review that asked for this reviewer correction, numbered as the workflow panels number rounds. Absent for every other prompt and for corrections delivered before rounds were recorded."`
}

// ListDeliveredPromptsResponse lists a session's delivered prompts, oldest first.
type ListDeliveredPromptsResponse struct {
	Prompts []DeliveredPromptResponse `json:"prompts"`
}

func (c *SessionActivityController) deliveredPrompts(w http.ResponseWriter, r *http.Request) {
	if c.Log == nil || c.Prompts == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/delivered-prompts")
		return
	}
	id := domain.SessionID(chi.URLParam(r, "sessionId"))
	if _, found, err := c.Log.SessionMode(r.Context(), id); err != nil {
		envelope.WriteError(w, r, err)
		return
	} else if !found {
		envelope.WriteAPIError(w, r, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", "Unknown session", nil)
		return
	}
	prompts, err := c.Prompts.ListDeliveredPrompts(r.Context(), id)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	out := make([]DeliveredPromptResponse, 0, len(prompts))
	for _, p := range prompts {
		item := DeliveredPromptResponse{ID: p.ID, Role: string(p.Role), Origin: string(p.Origin), Text: p.Text, CreatedAt: p.CreatedAt}
		if p.ReviewRound > 0 {
			round := p.ReviewRound
			item.ReviewRound = &round
		}
		out = append(out, item)
	}
	envelope.WriteJSON(w, http.StatusOK, ListDeliveredPromptsResponse{Prompts: out})
}
