package autoreview

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestEvaluateSessionRequiresReviewForIssueBranchSubPRs(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	off := false
	subPR := domain.PullRequest{URL: "pr1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "feat/issue-7"}
	directPR := domain.PullRequest{URL: "pr1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "main"}
	tests := []struct {
		name       string
		sessionOn  bool
		config     domain.ProjectConfig
		pr         domain.PullRequest
		want       bool
		wantReason string
	}{
		{name: "sub-PR with AutoReview off and autoMergeSubPrs unset", pr: subPR, want: true},
		{name: "sub-PR with autoMergeSubPrs off", config: domain.ProjectConfig{AutoMergeSubPRs: &off}, pr: subPR, wantReason: "disabled"},
		{name: "default-branch PR with AutoReview off", pr: directPR, wantReason: "disabled"},
		{name: "default-branch PR with project AutoReview on but session off", config: domain.ProjectConfig{AutoReview: true}, pr: directPR, wantReason: "disabled"},
		{name: "default-branch PR with session review on", sessionOn: true, pr: directPR, want: true},
		{name: "sub-PR with session review on and autoMergeSubPrs off", sessionOn: true, config: domain.ProjectConfig{AutoMergeSubPRs: &off}, pr: subPR, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{
				session: domain.SessionRecord{ID: "s1", ProjectID: "p1", Kind: domain.KindWorker, Harness: domain.AgentHarness("codex"), AutoReviewEnabled: tt.sessionOn, Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now.Add(-time.Minute)}},
				project: domain.ProjectRecord{ID: "p1", Config: tt.config},
				prs:     []domain.PullRequest{tt.pr},
			}
			trigger := &fakeTrigger{}
			resolver := func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil }
			result, err := New(store, trigger, Config{Clock: func() time.Time { return now }, DefaultBranch: resolver}).EvaluateSession(context.Background(), "s1")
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
