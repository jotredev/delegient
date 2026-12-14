package pr

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestIsIssueBranchPR(t *testing.T) {
	tests := []struct {
		name          string
		pr            domain.PullRequest
		defaultBranch string
		want          bool
	}{
		{name: "sub-PR into issue branch", pr: domain.PullRequest{SourceBranch: "worker/a", TargetBranch: "feat/7"}, defaultBranch: "main", want: true},
		{name: "target is default branch", pr: domain.PullRequest{SourceBranch: "feat/7", TargetBranch: "main"}, defaultBranch: "main"},
		{name: "source is default branch", pr: domain.PullRequest{SourceBranch: "main", TargetBranch: "feat/7"}, defaultBranch: "main"},
		{name: "head flagged as default branch", pr: domain.PullRequest{SourceBranch: "x", TargetBranch: "feat/7", HeadIsDefaultBranch: true}, defaultBranch: "main"},
		{name: "unknown default branch", pr: domain.PullRequest{SourceBranch: "a", TargetBranch: "b"}},
		{name: "unknown target", pr: domain.PullRequest{SourceBranch: "a"}, defaultBranch: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsIssueBranchPR(tt.pr, tt.defaultBranch); got != tt.want {
				t.Fatalf("IsIssueBranchPR = %v, want %v", got, tt.want)
			}
		})
	}
}
