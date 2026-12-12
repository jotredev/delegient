package controllers

import (
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// WorkflowPlanIDParam is the {planId} path parameter of workflow plan routes.
type WorkflowPlanIDParam struct {
	PlanID string `path:"planId" description:"Workflow plan identifier."`
}

// ListWorkflowPlansQuery is the query string of GET /api/v1/workflow-plans.
type ListWorkflowPlansQuery struct {
	ProjectID string `query:"projectId" description:"Project whose workflow plans to list."`
}

// WorkflowPlanResponse is the plan read model of one issue's workflow.
type WorkflowPlanResponse struct {
	Plan workflow.PlanView `json:"plan"`
}

// ListWorkflowPlansResponse lists a project's workflow plans, newest first.
type ListWorkflowPlansResponse struct {
	Plans []workflow.PlanView `json:"plans"`
}

// WorkflowTimeResponse is the data behind the Time tabs and the Gantt chart.
type WorkflowTimeResponse = workflow.TimeView

// PutWorkflowIssue names the parent issue of a submitted plan.
type PutWorkflowIssue struct {
	Number int    `json:"number"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// PutWorkflowSubIssue names the sub-issue of a submitted node.
type PutWorkflowSubIssue struct {
	Number int    `json:"number"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
}

// PutWorkflowCriterion is one acceptance criterion of a submitted sub-issue.
type PutWorkflowCriterion struct {
	Text       string `json:"text"`
	HowChecked string `json:"howChecked,omitempty"`
	Status     string `json:"status,omitempty" enum:",pending,met,unmet" description:"Result the orchestrator recorded for this criterion; empty when none."`
}

// PutWorkflowBrief is the sub-issue content of a submitted node. Omitting it
// keeps the stored brief.
type PutWorkflowBrief struct {
	Body         string                 `json:"body,omitempty"`
	Criteria     []PutWorkflowCriterion `json:"criteria,omitempty"`
	PlannedFiles []string               `json:"plannedFiles,omitempty"`
}

// PutWorkflowNode is one node of a submitted plan. Dependencies are sub-issue
// numbers of other nodes of the same plan.
type PutWorkflowNode struct {
	Kind            string              `json:"kind" enum:"worker,sync,e2e"`
	SubIssue        PutWorkflowSubIssue `json:"subIssue"`
	Branch          string              `json:"branch,omitempty"`
	EstimateSeconds *int64              `json:"estimateSeconds,omitempty"`
	DependsOn       []int               `json:"dependsOn,omitempty"`
	Brief           *PutWorkflowBrief   `json:"brief,omitempty"`
	// Agent, Model and Effort are what the orchestrator plans for this node.
	// They show until a worker is bound, then the worker's real values win. An
	// unknown agent is ignored.
	Agent  string `json:"agent,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// PutWorkflowPlanRequest replaces one plan's definition. Re-submitting keeps
// the worker bindings, time segments and estimates of nodes that remain.
type PutWorkflowPlanRequest struct {
	ProjectID             string            `json:"projectId"`
	OrchestratorSessionID string            `json:"orchestratorSessionId"`
	Issue                 PutWorkflowIssue  `json:"issue"`
	DefaultBranch         string            `json:"defaultBranch,omitempty"`
	FinalPRURL            string            `json:"finalPrUrl,omitempty"`
	Status                string            `json:"status,omitempty" enum:"planning,running,syncing,ready,integrated,abandoned"`
	EstimateSeconds       *int64            `json:"estimateSeconds,omitempty"`
	Nodes                 []PutWorkflowNode `json:"nodes"`
}
