package domain

import "testing"

// Provider branch names are literal: a branch really named origin/feat/19 is
// not the plan's feat/19 and gets no review exception.
func TestIsIssueBranchComparesNamesExactly(t *testing.T) {
	plans := []WorkflowPlan{{ProjectID: "p", IssueBranch: "feat/19"}}
	for branch, want := range map[string]bool{"feat/19": true, "origin/feat/19": false, "refs/heads/feat/19": false, "": false} {
		if got := IsIssueBranch(plans, "p", branch); got != want {
			t.Errorf("IsIssueBranch(%q) = %v, want %v", branch, got, want)
		}
	}
}
