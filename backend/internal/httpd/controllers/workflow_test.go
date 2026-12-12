package controllers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

type fakeWorkflow struct {
	plan   workflow.PlanView
	puts   []workflow.PutPlanInput
	putErr error
	time   workflow.TimeView
}

func (f *fakeWorkflow) PlanForSession(_ context.Context, id domain.SessionID) (workflow.PlanView, error) {
	if id != "orch" {
		return workflow.PlanView{}, apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "Unknown workflow plan")
	}
	return f.plan, nil
}
func (f *fakeWorkflow) PlanByID(_ context.Context, id domain.WorkflowPlanID) (workflow.PlanView, error) {
	if string(id) != f.plan.ID {
		return workflow.PlanView{}, apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "Unknown workflow plan")
	}
	return f.plan, nil
}
func (f *fakeWorkflow) ListPlans(context.Context, domain.ProjectID) ([]workflow.PlanView, error) {
	return nil, nil
}
func (f *fakeWorkflow) Time(context.Context, domain.WorkflowPlanID) (workflow.TimeView, error) {
	return f.time, nil
}
func (f *fakeWorkflow) PutPlan(_ context.Context, in workflow.PutPlanInput) (workflow.PlanView, error) {
	f.puts = append(f.puts, in)
	if f.putErr != nil {
		return workflow.PlanView{}, f.putErr
	}
	return f.plan, nil
}

func workflowRouter(svc controllers.WorkflowService) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { (&controllers.WorkflowController{Svc: svc}).Register(r) })
	return r
}

func samplePlanView() workflow.PlanView {
	est := int64(600)
	sid := "w1"
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	return workflow.PlanView{
		ID: "plan1", ProjectID: "p1", OrchestratorSessionID: "orch", Status: "running", ServerNow: now, UpdatedAt: now,
		Issue: workflow.IssueView{Number: 19, Branch: "feat/19"}, DefaultBranch: "main",
		Nodes: []workflow.NodeView{{
			ID: "n1", Kind: "worker", SubIssue: workflow.SubIssueView{Number: 41}, State: "working", StateSince: now, WorkerSessionID: &sid,
			DependsOn: []string{}, Dependencies: []workflow.DependencyView{}, EstimateSeconds: &est,
			Reviewer: &workflow.ReviewerView{State: "waiting_pr", Rounds: []workflow.RoundView{{RunID: "r1", Round: 1, RuleChecks: []workflow.RuleCheckView{}}}},
			Timing:   workflow.TimingView{Overrun: true},
			Usage:    workflow.UsageView{Available: true, CostKind: "none"},
		}},
		Totals: workflow.TotalsView{Usage: workflow.UsageView{CostKind: "none"}},
	}
}

func doWorkflow(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGetSessionWorkflowPlan404(t *testing.T) {
	rec := doWorkflow(t, workflowRouter(&fakeWorkflow{plan: samplePlanView()}), http.MethodGet, "/api/v1/sessions/none/workflow-plan", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "WORKFLOW_PLAN_NOT_FOUND") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}

func TestGetSessionWorkflowPlanJSONShape(t *testing.T) {
	rec := doWorkflow(t, workflowRouter(&fakeWorkflow{plan: samplePlanView()}), http.MethodGet, "/api/v1/sessions/orch/workflow-plan", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	plan := got["plan"].(map[string]any)
	for _, k := range []string{"id", "projectId", "orchestratorSessionId", "status", "issue", "defaultBranch", "finalPr", "estimateSeconds", "startedAt", "finishedAt", "serverNow", "updatedAt", "nodes", "totals"} {
		if _, ok := plan[k]; !ok {
			t.Errorf("plan is missing key %q", k)
		}
	}
	node := plan["nodes"].([]any)[0].(map[string]any)
	for _, k := range []string{"id", "kind", "position", "subIssue", "branch", "state", "stateSince", "workerSessionId", "agent", "model", "effort", "dependsOn", "dependencies", "pr", "reviewer", "estimateSeconds", "timing", "usage"} {
		if _, ok := node[k]; !ok {
			t.Errorf("node is missing key %q", k)
		}
	}
	round := node["reviewer"].(map[string]any)["rounds"].([]any)[0].(map[string]any)
	if _, ok := round["ruleChecks"].([]any); !ok {
		t.Errorf("round.ruleChecks must be an array: %v", round)
	}
	if _, ok := node["reviewer"].(map[string]any)["ruleChecksAvailable"]; !ok {
		t.Error("reviewer.ruleChecksAvailable missing")
	}
	if node["timing"].(map[string]any)["overrun"] != true {
		t.Error("timing.overrun missing or wrong")
	}
	if node["usage"].(map[string]any)["costKind"] != "none" {
		t.Error("usage.costKind missing")
	}
	if node["pr"] != nil {
		t.Error("a node without a sub-PR must serialize pr as null")
	}
}

func TestGetWorkflowPlanAndList(t *testing.T) {
	h := workflowRouter(&fakeWorkflow{plan: samplePlanView()})
	if rec := doWorkflow(t, h, http.MethodGet, "/api/v1/workflow-plans/plan1", ""); rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := doWorkflow(t, h, http.MethodGet, "/api/v1/workflow-plans/zzz", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get unknown: %d", rec.Code)
	}
	if rec := doWorkflow(t, h, http.MethodGet, "/api/v1/workflow-plans", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("list without projectId: %d", rec.Code)
	}
	rec := doWorkflow(t, h, http.MethodGet, "/api/v1/workflow-plans?projectId=p1", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"plans":[]`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
}

func TestPutWorkflowPlanInvalid400(t *testing.T) {
	svc := &fakeWorkflow{putErr: apierr.Invalid("WORKFLOW_PLAN_INVALID", "dependency cycle", nil)}
	rec := doWorkflow(t, workflowRouter(svc), http.MethodPut, "/api/v1/workflow-plans", `{"projectId":"p1","orchestratorSessionId":"orch","issue":{"number":19},"nodes":[]}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "WORKFLOW_PLAN_INVALID") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doWorkflow(t, workflowRouter(svc), http.MethodPut, "/api/v1/workflow-plans", `{"unknown":1}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_JSON") {
		t.Fatalf("unknown field: %d %s", rec.Code, rec.Body)
	}
	conflict := &fakeWorkflow{putErr: apierr.Conflict("WORKFLOW_NODE_IN_USE", "in use", nil)}
	if rec := doWorkflow(t, workflowRouter(conflict), http.MethodPut, "/api/v1/workflow-plans", `{"projectId":"p1","orchestratorSessionId":"orch","issue":{"number":19},"nodes":[]}`); rec.Code != http.StatusConflict {
		t.Fatalf("conflict: %d", rec.Code)
	}
}

func TestPutThenGetRoundTrip(t *testing.T) {
	svc := &fakeWorkflow{plan: samplePlanView()}
	h := workflowRouter(svc)
	body := `{"projectId":"p1","orchestratorSessionId":"orch","issue":{"number":19,"url":"u","title":"t","branch":"feat/19"},"defaultBranch":"main","status":"running","estimateSeconds":600,
	"nodes":[{"kind":"worker","subIssue":{"number":41,"title":"a"},"branch":"feat/41","estimateSeconds":300},{"kind":"worker","subIssue":{"number":42},"dependsOn":[41],"agent":"codex","model":" gpt-5 ","effort":"high"}]}`
	rec := doWorkflow(t, h, http.MethodPut, "/api/v1/workflow-plans", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	in := svc.puts[0]
	if in.ProjectID != "p1" || in.OrchestratorSessionID != "orch" || in.IssueNumber != 19 || in.IssueBranch != "feat/19" || in.DefaultBranch != "main" ||
		in.Status != domain.WorkflowPlanRunning || in.EstimateSeconds == nil || *in.EstimateSeconds != 600 || len(in.Nodes) != 2 {
		t.Fatalf("mapped input = %+v", in)
	}
	if n := in.Nodes[1]; n.SubIssueNumber != 42 || len(n.DependsOn) != 1 || n.DependsOn[0] != 41 || n.Kind != domain.WorkflowNodeWorker {
		t.Fatalf("node = %+v", n)
	}
	if n := in.Nodes[1]; n.PlannedAgent != "codex" || n.PlannedModel != "gpt-5" || n.PlannedEffort != "high" {
		t.Fatalf("planned values = %+v", n)
	}
	var put map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &put)
	get := doWorkflow(t, h, http.MethodGet, "/api/v1/workflow-plans/plan1", "")
	var got map[string]any
	_ = json.Unmarshal(get.Body.Bytes(), &got)
	if put["plan"].(map[string]any)["id"] != got["plan"].(map[string]any)["id"] {
		t.Fatal("PUT and GET must return the same plan")
	}
}

func TestTimeResponseOpenSegmentHasNullEndedAt(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	end := now.Add(time.Minute)
	svc := &fakeWorkflow{time: workflow.TimeView{
		ServerNow: now,
		Segments: []workflow.SegmentView{
			{ID: 1, NodeID: "n1", SubjectKind: "worker", State: "working", StartedAt: now, EndedAt: &end},
			{ID: 2, NodeID: "n1", SubjectKind: "worker", State: "stopped", StartedAt: end},
		},
		PerNode: []workflow.NodeTimeView{{NodeID: "n1", WorkSeconds: 60}},
	}}
	rec := doWorkflow(t, workflowRouter(svc), http.MethodGet, "/api/v1/workflow-plans/plan1/time", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body)
	}
	var got struct {
		ServerNow string `json:"serverNow"`
		Segments  []map[string]any
		PerNode   []map[string]any
		Totals    map[string]any
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Segments[0]["endedAt"] == nil || got.Segments[1]["endedAt"] != nil {
		t.Fatalf("segments = %v", got.Segments)
	}
	if _, present := got.Segments[1]["endedAt"]; !present {
		t.Fatal("an open segment must carry endedAt:null, not omit it")
	}
	if got.Totals == nil || got.PerNode[0]["workSeconds"] != float64(60) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestWorkflowRoutesNotImplementedWithoutService(t *testing.T) {
	rec := doWorkflow(t, workflowRouter(nil), http.MethodGet, "/api/v1/workflow-plans/x", "")
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d", rec.Code)
	}
}
