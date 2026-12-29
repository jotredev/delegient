package sessionmanager

import (
	"context"
	"fmt"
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
	direct := plan
	direct.IssueBranch = ""
	for name, tc := range map[string]struct {
		session domain.SessionID
		issue   domain.IssueID
		base    string // recorded DiffBaseRef
		plans   []domain.WorkflowPlan
		part    bool
	}{
		"based on the issue branch":          {"mer-1", "", "origin/feat/19", []domain.WorkflowPlan{plan}, true},
		"recorded as a full remote ref":      {"mer-1", "", "refs/remotes/origin/feat/19", []domain.WorkflowPlan{plan}, true},
		"branch literally named origin/...":  {"mer-1", "", "origin/origin/feat/19", []domain.WorkflowPlan{plan}, false},
		"based on main despite a plan issue": {"mer-1", "21", "origin/main", []domain.WorkflowPlan{plan}, false},
		"no recorded base, sub-issue":        {"mer-1", "21", "", []domain.WorkflowPlan{plan}, true},
		"no recorded base, bound to a node":  {"mer-bound", "", "HEAD", []domain.WorkflowPlan{plan}, true},
		"no recorded base, outside the plan": {"mer-1", "30", "", []domain.WorkflowPlan{plan}, false},
		"plan without an issue branch":       {"mer-bound", "21", "", []domain.WorkflowPlan{direct}, false},
		"same branch in another project":     {"mer-1", "21", "origin/feat/19", []domain.WorkflowPlan{other}, false},
		"no plan":                            {"mer-1", "21", "origin/feat/19", nil, false},
	} {
		for _, optIn := range []bool{true, false} {
			m, st := issuePartManager(optIn, tc.plans)
			st.sessions[tc.session] = domain.SessionRecord{ID: tc.session, ProjectID: "mer", Kind: domain.KindWorker, IssueID: tc.issue,
				Metadata: domain.SessionMetadata{DiffBaseRef: tc.base}}
			got, err := m.buildSystemPrompt(context.Background(), domain.KindWorker, "mer", tc.session, "", false, taskTypePromptInput{})
			if err != nil {
				t.Fatal(err)
			}
			checkReviewPolicy(t, fmt.Sprintf("%s (opt-in %v)", name, optIn), got, tc.part)
		}
	}
}

func issuePartManager(optIn bool, plans []domain.WorkflowPlan) (*Manager, *fakeStore) {
	m, st, _, _ := newManager()
	project := st.projects["mer"]
	project.RepoOriginURL = "https://github.com/acme/mercury"
	project.Config.WorkersRequestReview = optIn
	st.projects["mer"] = project
	m.store = planFakeStore{fakeStore: st, plans: plans}
	return m, st
}

func checkReviewPolicy(t *testing.T, name, system string, part bool) {
	t.Helper()
	if told := strings.Contains(system, "do not run `delegient review trigger` for its pull request"); told != part {
		t.Errorf("%s: told not to request = %v, want %v", name, told, part)
	}
	asks := strings.Contains(system, "This project asks workers to request it") || strings.Contains(system, "This project leaves starting a review to people")
	if asks == part {
		t.Errorf("%s: project review policy shown = %v", name, asks)
	}
}

// At spawn the task and the standing instructions agree, and the requested base
// alone decides, whatever the issue number says.
func TestSpawnTextsMarkOnlyPlanBasesAsParts(t *testing.T) {
	plan := domain.WorkflowPlan{ProjectID: "mer", IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{{SubIssueNumber: 21}}}
	for name, tc := range map[string]struct {
		base  string
		issue domain.IssueID
		part  bool
	}{
		"plan base without an issue":  {"feat/19", "", true},
		"stacked base":                {"feature/a", "21", false},
		"plan issue without the base": {"", "21", false},
	} {
		m, st := issuePartManager(true, []domain.WorkflowPlan{plan})
		st.sessions["mer-1"] = domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Kind: domain.KindWorker, IssueID: tc.issue}
		prompt, system, err := m.spawnTexts(context.Background(), ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, IssueID: tc.issue, Prompt: "Add search", BaseBranch: tc.base}, "mer-1")
		if err != nil {
			t.Fatal(err)
		}
		if tc.base != "" {
			if got := strings.Contains(prompt, "Do not request a built-in review"); got != tc.part {
				t.Errorf("%s: task says not to request = %v, want %v", name, got, tc.part)
			}
		}
		checkReviewPolicy(t, name, system, tc.part)
	}
}
