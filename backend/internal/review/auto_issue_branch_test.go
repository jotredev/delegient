package review

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestAutoTriggerNeverReviewsIssueBranchSubPRs(t *testing.T) {
	const defaultBranch = "main"
	subPR := domain.PullRequest{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "feat/issue-7"}
	directPR := domain.PullRequest{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: defaultBranch}
	lookalikePR := subPR
	lookalikePR.TargetBranch = "origin/feat/issue-7"
	tests := []struct {
		name        string
		autoReview  bool
		sessionOn   bool
		pr          domain.PullRequest
		resolver    DefaultBranchResolver
		noPlan      bool
		wantCreated bool
	}{
		{name: "stacked PR without a plan keeps the project's mandatory review", pr: subPR, noPlan: true, wantCreated: true},
		{name: "stacked PR without a plan keeps the session review", sessionOn: true, pr: subPR, noPlan: true, wantCreated: true},
		{name: "a branch literally named origin/... keeps the mandatory review", pr: lookalikePR, wantCreated: true},
		{name: "sub-PR with every switch off", pr: subPR},
		{name: "sub-PR with project AutoReview on", autoReview: true, pr: subPR},
		{name: "sub-PR with session review on", autoReview: true, sessionOn: true, pr: subPR},
		{name: "default-branch PR not reviewed with AutoReview off", pr: directPR},
		{name: "default-branch PR not reviewed when only the project has AutoReview on", autoReview: true, pr: directPR},
		{name: "default-branch PR reviewed when session review is on", sessionOn: true, pr: directPR, wantCreated: true},
		{name: "session review stays on when the default branch is unresolved", sessionOn: true, pr: directPR, wantCreated: true,
			resolver: func(context.Context, domain.ProjectRecord) (string, error) { return "", errors.New("no git") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worker := liveWorker()
			worker.AutoReviewEnabled = tt.sessionOn
			store := &fakeStore{}
			launcher := &fakeLauncher{handle: "review-mer-1"}
			projects := fakeProjects{cfg: domain.ProjectConfig{AutoReview: tt.autoReview}}
			resolver := tt.resolver
			if resolver == nil {
				resolver = func(context.Context, domain.ProjectRecord) (string, error) { return defaultBranch, nil }
			}
			plans := fakePlans{{ProjectID: worker.ProjectID, IssueBranch: "feat/issue-7"}}
			if tt.noPlan {
				plans = nil
			}
			ids := 0
			eng := New(Deps{
				Store: store, Sessions: fakeSessions{rec: worker, ok: true}, PRs: fakePRs{prs: []domain.PullRequest{tt.pr}},
				Projects: projects, Launcher: launcher, DefaultBranch: resolver, Plans: plans,
				Clock: func() time.Time { return time.Unix(0, 0).UTC() },
				NewID: func() string { ids++; return "id-" + string(rune('0'+ids)) },
			})
			result, err := triggerWithSource(context.Background(), eng, "mer-1", domain.ReviewerClaudeCode, domain.AgentConfig{}, domain.ReviewTriggerAuto)
			if err != nil {
				t.Fatalf("TriggerWithSource: %v", err)
			}
			if result.Created != tt.wantCreated || launcher.spawned != tt.wantCreated {
				t.Fatalf("created=%v spawned=%v, want %v (skip=%q)", result.Created, launcher.spawned, tt.wantCreated, result.SkipReason)
			}
			if !tt.wantCreated && result.SkipReason != "disabled" {
				t.Fatalf("skip reason = %q, want disabled", result.SkipReason)
			}
		})
	}
}

type fakePlans []domain.WorkflowPlan

func (p fakePlans) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return p, nil
}

func TestManualTriggerStillReviewsIssueBranchSubPR(t *testing.T) {
	store := &fakeStore{}
	launcher := &fakeLauncher{handle: "review-mer-1"}
	eng := New(Deps{
		Store: store, Sessions: fakeSessions{rec: liveWorker(), ok: true},
		PRs:      fakePRs{prs: []domain.PullRequest{{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "feat/issue-7"}}},
		Projects: fakeProjects{}, Launcher: launcher,
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		Clock:         func() time.Time { return time.Unix(0, 0).UTC() },
		NewID:         func() string { return "id-1" },
	})
	result, err := triggerWithSource(context.Background(), eng, "mer-1", domain.ReviewerClaudeCode, domain.AgentConfig{}, domain.ReviewTriggerManual)
	if err != nil || !result.Created || !launcher.spawned {
		t.Fatalf("created=%v spawned=%v err=%v", result.Created, launcher.spawned, err)
	}
}
