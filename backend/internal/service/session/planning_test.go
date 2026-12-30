package session

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat is listed by the planning API only, and claims no pull request.
func TestPlanningChatIsNotASessionOfTheLists(t *testing.T) {
	planner := domain.SessionRecord{ID: "p", Kind: domain.KindPlanner, Metadata: domain.SessionMetadata{WorkspacePath: "/repo"}}
	live := true
	for name, filter := range map[string]ListFilter{
		"everything": {}, "live": {Active: &live}, "workers": {Kind: domain.KindWorker},
		"orchestrators": {Kind: domain.KindOrchestrator}, "orchestrator only": {OrchestratorOnly: true}, "fresh": {Fresh: true},
	} {
		if matchesSessionFilter(planner, filter) {
			t.Errorf("%s lists a planning chat", name)
		}
	}
	st := newFakeStore()
	st.sessions["p"] = planner
	svc := NewWithDeps(Deps{Store: st})
	if _, err := svc.ClaimPR(context.Background(), "p", "7", ClaimPROptions{}); !errors.Is(err, ErrSessionNotClaimable) {
		t.Fatalf("claim = %v, want not claimable", err)
	}
}

type issueTracker struct {
	ports.Tracker
	asked []domain.TrackerID
}

func (t *issueTracker) Get(_ context.Context, id domain.TrackerID) (domain.Issue, error) {
	t.asked = append(t.asked, id)
	return domain.Issue{ID: id, Title: "An issue"}, nil
}

// Planning reads an issue from whichever tracker the project's origin is on.
func TestProjectIssueReadsGitHubAndGitLab(t *testing.T) {
	for origin, want := range map[string]domain.TrackerID{
		"https://github.com/acme/repo.git":       {Provider: domain.TrackerProviderGitHub, Native: "acme/repo#7"},
		"git@gitlab.com:group/sub/repo.git":      {Provider: domain.TrackerProviderGitLab, Native: "group/sub/repo#7"},
		"https://gitlab.example.com/group/r.git": {Provider: domain.TrackerProviderGitLab, Native: "group/r#7", Host: "gitlab.example.com"},
	} {
		st := newFakeStore()
		st.projects["p"] = domain.ProjectRecord{ID: "p", RepoOriginURL: origin}
		tracker := &issueTracker{}
		svc := NewWithDeps(Deps{Store: st, Tracker: tracker})
		if _, err := svc.ProjectIssue(context.Background(), "p", 7); err != nil {
			t.Fatalf("%s: %v", origin, err)
		}
		if len(tracker.asked) != 1 || tracker.asked[0] != want {
			t.Errorf("%s asked %+v, want %+v", origin, tracker.asked, want)
		}
	}
}
