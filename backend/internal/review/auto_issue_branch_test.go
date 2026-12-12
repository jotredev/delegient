package review

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestAutoTriggerRequiredForIssueBranchSubPRs(t *testing.T) {
	off := false
	const defaultBranch = "main"
	subPR := domain.PullRequest{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: "feat/issue-7"}
	directPR := domain.PullRequest{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "sha1", SourceBranch: "worker/a", TargetBranch: defaultBranch}
	tests := []struct {
		name        string
		autoReview  bool
		sessionOn   bool
		autoMerge   *bool
		pr          domain.PullRequest
		resolver    DefaultBranchResolver
		wantCreated bool
	}{
		{name: "sub-PR reviewed with AutoReview off and autoMergeSubPrs unset", pr: subPR, wantCreated: true},
		{name: "sub-PR not reviewed when autoMergeSubPrs is off", autoMerge: &off, pr: subPR},
		{name: "default-branch PR not reviewed with AutoReview off", pr: directPR},
		{name: "default-branch PR not reviewed when only the project has AutoReview on", autoReview: true, pr: directPR},
		{name: "default-branch PR reviewed when session review is on", sessionOn: true, pr: directPR, wantCreated: true},
		{name: "sub-PR not reviewed when default branch is unresolved", pr: subPR, resolver: func(context.Context, domain.ProjectRecord) (string, error) { return "", errors.New("no git") }},
		{name: "sub-PR reviewed when session review is on", sessionOn: true, autoMerge: &off, pr: subPR, wantCreated: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worker := liveWorker()
			worker.AutoReviewEnabled = tt.sessionOn
			store := &fakeStore{}
			launcher := &fakeLauncher{handle: "review-mer-1"}
			projects := fakeProjects{cfg: domain.ProjectConfig{AutoReview: tt.autoReview, AutoMergeSubPRs: tt.autoMerge}}
			resolver := tt.resolver
			if resolver == nil {
				resolver = func(context.Context, domain.ProjectRecord) (string, error) { return defaultBranch, nil }
			}
			ids := 0
			eng := New(Deps{
				Store: store, Sessions: fakeSessions{rec: worker, ok: true}, PRs: fakePRs{prs: []domain.PullRequest{tt.pr}},
				Projects: projects, Launcher: launcher, DefaultBranch: resolver,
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
