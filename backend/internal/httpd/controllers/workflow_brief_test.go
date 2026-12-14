package controllers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

func TestPutWorkflowPlanMapsBrief(t *testing.T) {
	svc := &fakeWorkflow{plan: samplePlanView()}
	body := `{"projectId":"p1","orchestratorSessionId":"orch","issue":{"number":19},
	"nodes":[{"kind":"worker","subIssue":{"number":41},"brief":{"body":"do it","criteria":[{"text":"works","howChecked":"test","status":"met"},{"text":"docs"}],"plannedFiles":["a.go"]}},
	{"kind":"worker","subIssue":{"number":42}}]}`
	if rec := doWorkflow(t, workflowRouter(svc), http.MethodPut, "/api/v1/workflow-plans", body); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	b := svc.puts[0].Nodes[0].Brief
	if b == nil || b.Body != "do it" || len(b.Criteria) != 2 || b.Criteria[0].Status != domain.CriterionMet || b.Criteria[0].HowChecked != "test" ||
		b.Criteria[1].Status != "" || len(b.PlannedFiles) != 1 {
		t.Fatalf("mapped brief = %+v", b)
	}
	if svc.puts[0].Nodes[1].Brief != nil {
		t.Fatal("a node without a brief must keep none so the stored one is kept")
	}
}

func TestGetWorkflowPlanBriefIsOptionalInJSON(t *testing.T) {
	plan := samplePlanView()
	plan.Nodes = append(plan.Nodes, plan.Nodes[0])
	plan.Nodes[0].Brief = &workflow.BriefView{Body: "do it", Criteria: []workflow.CriterionView{{Text: "works", Status: "unmet"}}, PlannedFiles: []string{"a.go"}}
	rec := doWorkflow(t, workflowRouter(&fakeWorkflow{plan: plan}), http.MethodGet, "/api/v1/workflow-plans/plan1", "")
	var got struct {
		Plan struct {
			Nodes []map[string]any `json:"nodes"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	brief, ok := got.Plan.Nodes[0]["brief"].(map[string]any)
	if !ok || brief["body"] != "do it" || brief["plannedFiles"].([]any)[0] != "a.go" {
		t.Fatalf("brief = %v", got.Plan.Nodes[0]["brief"])
	}
	if crit := brief["criteria"].([]any)[0].(map[string]any); crit["status"] != "unmet" || crit["howChecked"] != "" {
		t.Fatalf("criterion = %v", crit)
	}
	if _, present := got.Plan.Nodes[1]["brief"]; present {
		t.Fatal("a node without a brief must omit the key")
	}
}
