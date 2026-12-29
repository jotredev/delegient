package autoreview

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestEvaluateSessionNeverReviewsIssueBranchSubPRs(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	subPR := domain.PullRequest{URL: "pr1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "feat/issue-7"}
	directPR := domain.PullRequest{URL: "pr1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "main"}
	stackParent := domain.PullRequest{URL: "pr0", Number: 2, HeadSHA: "sha0", SourceBranch: "worker/base", TargetBranch: "main", Merged: true}
	stacked := domain.PullRequest{URL: "pr1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "worker/base"}
	tests := []struct {
		name       string
		sessionOn  bool
		config     domain.ProjectConfig
		pr         domain.PullRequest
		extra      []domain.PullRequest
		want       bool
		noPlan     bool
		wantReason string
	}{
		{name: "stacked PR without a plan keeps the project's mandatory review", pr: subPR, noPlan: true, want: true},
		{name: "sub-PR with every switch off", pr: subPR, wantReason: "disabled"},
		{name: "sub-PR with project AutoReview on", config: domain.ProjectConfig{AutoReview: true}, pr: subPR, wantReason: "disabled"},
		{name: "sub-PR with session review on", sessionOn: true, config: domain.ProjectConfig{AutoReview: true}, pr: subPR, wantReason: "disabled"},
		{name: "default-branch PR with AutoReview off", pr: directPR, wantReason: "disabled"},
		{name: "default-branch PR with project AutoReview on but session off", config: domain.ProjectConfig{AutoReview: true}, pr: directPR, wantReason: "disabled"},
		{name: "default-branch PR with session review on", sessionOn: true, pr: directPR, want: true},
		{name: "PR stacked on the same session's branch is not a sub-PR", sessionOn: true, pr: stacked, extra: []domain.PullRequest{stackParent}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{
				session: domain.SessionRecord{ID: "s1", ProjectID: "p1", Kind: domain.KindWorker, Harness: domain.AgentHarness("codex"), AutoReviewEnabled: tt.sessionOn, Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now.Add(-time.Minute)}},
				project: domain.ProjectRecord{ID: "p1", Config: tt.config},
				prs:     append([]domain.PullRequest{tt.pr}, tt.extra...),
			}
			plans := fakePlans{{ProjectID: "p1", IssueBranch: "feat/issue-7"}}
			if tt.noPlan {
				plans = nil
			}
			trigger := &fakeTrigger{}
			resolver := func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil }
			result, err := New(store, trigger, Config{Clock: func() time.Time { return now }, DefaultBranch: resolver, Plans: plans}).EvaluateSession(context.Background(), "s1")
			if err != nil {
				t.Fatal(err)
			}
			if result.Triggered != tt.want || (trigger.calls == 1) != tt.want {
				t.Fatalf("triggered=%v calls=%d, want %v (reason=%s)", result.Triggered, trigger.calls, tt.want, result.Reason)
			}
			if tt.wantReason != "" && result.Reason != tt.wantReason {
				t.Fatalf("reason=%q, want %q", result.Reason, tt.wantReason)
			}
		})
	}
}

func TestEvaluateSessionNeverReviewsAnOrchestratorsFinalPR(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{
		session: domain.SessionRecord{ID: "s1", ProjectID: "p1", Kind: domain.KindOrchestrator, Harness: domain.AgentHarness("codex"), AutoReviewEnabled: true, Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now.Add(-time.Minute)}},
		project: domain.ProjectRecord{ID: "p1", Config: domain.ProjectConfig{AutoReview: true}},
		prs:     []domain.PullRequest{{URL: "pr9", Number: 9, HeadSHA: "sha9", SourceBranch: "feat/19-x", TargetBranch: "main"}},
	}
	trigger := &fakeTrigger{}
	result, err := New(store, trigger, Config{Clock: func() time.Time { return now }}).EvaluateSession(context.Background(), "s1")
	if err != nil || result.Triggered || trigger.calls != 0 {
		t.Fatalf("result = %+v, calls = %d, err = %v", result, trigger.calls, err)
	}
}

type fakePlans []domain.WorkflowPlan

func (p fakePlans) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return p, nil
}
