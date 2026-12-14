package controllers

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// WorkflowService is the workflow plan read and write surface.
type WorkflowService interface {
	PlanForSession(ctx context.Context, sessionID domain.SessionID) (workflow.PlanView, error)
	PlanByID(ctx context.Context, id domain.WorkflowPlanID) (workflow.PlanView, error)
	ListPlans(ctx context.Context, projectID domain.ProjectID) ([]workflow.PlanView, error)
	Time(ctx context.Context, id domain.WorkflowPlanID) (workflow.TimeView, error)
	PutPlan(ctx context.Context, in workflow.PutPlanInput) (workflow.PlanView, error)
}

// WorkflowController serves the workflow plan routes.
type WorkflowController struct{ Svc WorkflowService }

// Register mounts the workflow plan routes on r.
func (c *WorkflowController) Register(r chi.Router) {
	r.Get("/sessions/{sessionId}/workflow-plan", c.sessionPlan)
	r.Get("/workflow-plans", c.list)
	r.Put("/workflow-plans", c.put)
	r.Get("/workflow-plans/{planId}", c.get)
	r.Get("/workflow-plans/{planId}/time", c.time)
}

func (c *WorkflowController) sessionPlan(w http.ResponseWriter, r *http.Request) {
	if c.Svc == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/workflow-plan")
		return
	}
	view, err := c.Svc.PlanForSession(r.Context(), domain.SessionID(chi.URLParam(r, "sessionId")))
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, WorkflowPlanResponse{Plan: view})
}

func (c *WorkflowController) get(w http.ResponseWriter, r *http.Request) {
	if c.Svc == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/workflow-plans/{planId}")
		return
	}
	view, err := c.Svc.PlanByID(r.Context(), domain.WorkflowPlanID(chi.URLParam(r, "planId")))
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, WorkflowPlanResponse{Plan: view})
}

func (c *WorkflowController) list(w http.ResponseWriter, r *http.Request) {
	if c.Svc == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/workflow-plans")
		return
	}
	projectID := r.URL.Query().Get("projectId")
	if projectID == "" {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_QUERY", "projectId is required", nil)
		return
	}
	plans, err := c.Svc.ListPlans(r.Context(), domain.ProjectID(projectID))
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	if plans == nil {
		plans = []workflow.PlanView{}
	}
	envelope.WriteJSON(w, http.StatusOK, ListWorkflowPlansResponse{Plans: plans})
}

func (c *WorkflowController) time(w http.ResponseWriter, r *http.Request) {
	if c.Svc == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/workflow-plans/{planId}/time")
		return
	}
	view, err := c.Svc.Time(r.Context(), domain.WorkflowPlanID(chi.URLParam(r, "planId")))
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, view)
}

func (c *WorkflowController) put(w http.ResponseWriter, r *http.Request) {
	if c.Svc == nil {
		apispec.NotImplemented(w, r, "PUT", "/api/v1/workflow-plans")
		return
	}
	var req PutWorkflowPlanRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_JSON", "Invalid JSON body", nil)
		return
	}
	in := workflow.PutPlanInput{
		ProjectID: domain.ProjectID(req.ProjectID), OrchestratorSessionID: domain.SessionID(req.OrchestratorSessionID),
		IssueNumber: req.Issue.Number, IssueURL: req.Issue.URL, IssueTitle: req.Issue.Title, IssueBranch: req.Issue.Branch,
		DefaultBranch: req.DefaultBranch, FinalPRURL: req.FinalPRURL, Status: domain.WorkflowPlanStatus(req.Status),
		EstimateSeconds: req.EstimateSeconds,
	}
	for _, n := range req.Nodes {
		in.Nodes = append(in.Nodes, workflow.PutNodeInput{
			Kind: domain.WorkflowNodeKind(n.Kind), SubIssueNumber: n.SubIssue.Number, SubIssueURL: n.SubIssue.URL,
			SubIssueTitle: n.SubIssue.Title, Branch: n.Branch, EstimateSeconds: n.EstimateSeconds, DependsOn: n.DependsOn,
			Brief: putBrief(n.Brief), PlannedAgent: strings.TrimSpace(n.Agent), PlannedModel: strings.TrimSpace(n.Model), PlannedEffort: strings.TrimSpace(n.Effort),
		})
	}
	view, err := c.Svc.PutPlan(r.Context(), in)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, WorkflowPlanResponse{Plan: view})
}

func putBrief(b *PutWorkflowBrief) *domain.WorkflowNodeBrief {
	if b == nil {
		return nil
	}
	out := &domain.WorkflowNodeBrief{Body: b.Body, PlannedFiles: b.PlannedFiles}
	for _, c := range b.Criteria {
		out.Criteria = append(out.Criteria, domain.WorkflowCriterion{Text: c.Text, HowChecked: c.HowChecked, Status: domain.CriterionStatus(c.Status)})
	}
	return out
}
