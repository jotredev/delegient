package session

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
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
