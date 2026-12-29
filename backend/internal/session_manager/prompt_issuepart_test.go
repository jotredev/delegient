package sessionmanager

import (
	"context"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type planFakeStore struct {
	*fakeStore
	plans []domain.WorkflowPlan
}

func (s planFakeStore) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return s.plans, nil
}

// A part of an issue is reviewed only on the final PR, so its standing
// instructions never tell it to request a review. A direct PR is unchanged.
func TestIssuePartWorkersAreNotToldToRequestReviews(t *testing.T) {
	plan := domain.WorkflowPlan{ProjectID: "mer", IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{
		{SubIssueNumber: 21},
		{SubIssueNumber: 22, WorkerSessionID: "mer-bound"},
	}}
	other := plan
	other.ProjectID = "other"
	for name, tc := range map[string]struct {
		session domain.SessionID
		issue   domain.IssueID
		plans   []domain.WorkflowPlan
		part    bool
	}{
		"sub-issue of a plan":            {"mer-1", "21", []domain.WorkflowPlan{plan}, true},
		"worker bound to a node":         {"mer-bound", "", []domain.WorkflowPlan{plan}, true},
		"issue outside the plan":         {"mer-1", "30", []domain.WorkflowPlan{plan}, false},
		"same number in another project": {"mer-1", "21", []domain.WorkflowPlan{other}, false},
		"no plan":                        {"mer-1", "21", nil, false},
	} {
		for _, optIn := range []bool{true, false} {
			m, st, _, _ := newManager()
			project := st.projects["mer"]
			project.RepoOriginURL = "https://github.com/acme/mercury"
			project.Config.WorkersRequestReview = optIn
			st.projects["mer"] = project
			st.sessions[tc.session] = domain.SessionRecord{ID: tc.session, ProjectID: "mer", Kind: domain.KindWorker, IssueID: tc.issue}
			m.store = planFakeStore{fakeStore: st, plans: tc.plans}
			got, err := m.buildSystemPrompt(context.Background(), domain.KindWorker, "mer", tc.session, "", false, taskTypePromptInput{})
			if err != nil {
				t.Fatal(err)
			}
			if told := strings.Contains(got, "do not run `delegient review trigger` for its pull request"); told != tc.part {
				t.Errorf("%s (opt-in %v): told not to request = %v, want %v", name, optIn, told, tc.part)
			}
			asks := strings.Contains(got, "This project asks workers to request it") || strings.Contains(got, "This project leaves starting a review to people")
			if asks == tc.part {
				t.Errorf("%s (opt-in %v): project review policy shown = %v", name, optIn, asks)
			}
		}
	}
}

// Only a task based on a plan's issue branch is told the part is not reviewed.
func TestSpawnTextsMarkOnlyPlanBasesAsParts(t *testing.T) {
	for base, part := range map[string]bool{"feat/19": true, "feature/a": false} {
		m, st, _, _ := newManager()
		m.store = planFakeStore{fakeStore: st, plans: []domain.WorkflowPlan{{ProjectID: "mer", IssueBranch: "feat/19"}}}
		prompt, _, err := m.spawnTexts(context.Background(), ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, Prompt: "Add search", BaseBranch: base}, "mer-1")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(prompt, "Do not request a built-in review"); got != part {
			t.Errorf("base %s: told not to request = %v, want %v", base, got, part)
		}
	}
}
