package lifecycle

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type roundsStore struct {
	*fakeStore
	runs []domain.ReviewRun
}

func (s roundsStore) ListReviewRunsBySession(context.Context, domain.SessionID) ([]domain.ReviewRun, error) {
	return s.runs, nil
}

func TestReviewCommentsStopAtTheRoundLimitButManualOnesDoNot(t *testing.T) {
	one := 1
	st := newFakeStore()
	st.projects["p"] = domain.ProjectRecord{ID: "p", Config: domain.ProjectConfig{ReviewRounds: &one}}
	run := func(sha, review string, source domain.ReviewTriggerSource) domain.ReviewRun {
		return domain.ReviewRun{PRURL: "pr", TargetSHA: sha, GithubReviewID: review, TriggerSource: source, Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested}
	}
	comments := []domain.PullRequestComment{{ID: "first", ReviewID: "r1"}, {ID: "second", ReviewID: "r2"}, {ID: "asked", ReviewID: "r3"}, {ID: "person"}}
	rec := domain.SessionRecord{ID: "s", ProjectID: "p"}

	deliver := func(runs ...domain.ReviewRun) []string {
		m := New(roundsStore{st, runs}, &fakeMessenger{})
		got, err := m.withoutHeldReviewComments(context.Background(), rec, "pr", comments)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, c := range got {
			ids = append(ids, c.ID)
		}
		return ids
	}

	if got := deliver(run("a", "r1", domain.ReviewTriggerAgent)); len(got) != 4 {
		t.Fatalf("with a round left everything goes to the worker, got %v", got)
	}
	got := deliver(run("a", "r1", domain.ReviewTriggerAgent), run("b", "r2", domain.ReviewTriggerAgent), run("c", "r3", domain.ReviewTriggerManual))
	if len(got) != 2 || got[0] != "asked" || got[1] != "person" {
		t.Fatalf("past the limit only a manual pass and people are delivered, got %v", got)
	}
}
