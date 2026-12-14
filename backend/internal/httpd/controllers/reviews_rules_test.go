package controllers_test

import (
	"net/http"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSubmitMapsRuleChecksToService(t *testing.T) {
	svc := &fakeReviewService{}
	srv := newReviewTestServer(t, svc)

	body, status, _ := doRequest(t, srv, "POST", "/api/v1/sessions/mer-1/reviews/submit",
		`{"runId":"run-1","verdict":"approved","body":"ok","ruleChecks":[{"ruleId":"AGENTS.md:57","status":"passed"},{"ruleId":"delegient:tests","status":"failed"}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body=%s", status, body)
	}
	if len(svc.submitted) != 1 {
		t.Fatalf("submitted = %+v", svc.submitted)
	}
	want := []domain.ReviewRuleResult{
		{RuleID: "AGENTS.md:57", Status: domain.ReviewRuleStatusPassed},
		{RuleID: "delegient:tests", Status: domain.ReviewRuleStatusFailed},
	}
	got := svc.submitted[0].RuleResults
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("rule results = %+v, want %+v", got, want)
	}
}

func TestSubmitBatchMapsRuleChecksPerItem(t *testing.T) {
	svc := &fakeReviewService{}
	srv := newReviewTestServer(t, svc)

	body, status, _ := doRequest(t, srv, "POST", "/api/v1/sessions/mer-1/reviews/submit",
		`{"reviews":[{"runId":"run-1","verdict":"approved","ruleChecks":[{"ruleId":"a","status":"passed"}]},{"runId":"run-2","verdict":"changes_requested","body":"x","ruleChecks":[{"ruleId":"b","status":"failed"}]}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body=%s", status, body)
	}
	if len(svc.submitted) != 2 ||
		len(svc.submitted[0].RuleResults) != 1 || svc.submitted[0].RuleResults[0].RuleID != "a" ||
		len(svc.submitted[1].RuleResults) != 1 || svc.submitted[1].RuleResults[0].Status != domain.ReviewRuleStatusFailed {
		t.Fatalf("submitted = %+v", svc.submitted)
	}
}
