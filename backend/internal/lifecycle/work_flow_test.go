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
		got, _, err := m.withoutHeldReviewComments(context.Background(), rec, "pr", comments)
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

type plansStore struct {
	*fakeStore
	plans []domain.WorkflowPlan
}

func (s plansStore) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return s.plans, nil
}

// A part Delegient does not join is the person's to merge, so they are told,
// even when the worker carries automatic review.
func TestAPartJoinedByHandKeepsItsReadyNotice(t *testing.T) {
	for _, join := range []bool{true, false} {
		st := newFakeStore()
		st.projects["p"] = domain.ProjectRecord{ID: "p", Config: domain.ProjectConfig{AutoReview: true, AutoMergeSubPRs: &join}}
		m := New(plansStore{st, []domain.WorkflowPlan{{ProjectID: "p", IssueBranch: "feat/19"}}}, &fakeMessenger{})
		rec := domain.SessionRecord{ID: "s", ProjectID: "p", Kind: domain.KindWorker, AutoReviewEnabled: true}
		if got := m.flowSendsReadyNotice(rec, "feat/19"); got != join {
			t.Fatalf("joining %v: the work flow sends the notice = %v", join, got)
		}
		if !m.flowSendsReadyNotice(rec, "main") {
			t.Fatalf("joining %v: a reviewed PR into main is still the work flow's to announce", join)
		}
	}
}

// A person's comment arriving during the last re-check cannot be told apart
// from the pass's own yet, so it is asked for again instead of being lost.
func TestACommentHeldByARunningPassIsDeliveredOnceItEnds(t *testing.T) {
	one := 1
	st := newFakeStore()
	st.projects["p"] = domain.ProjectRecord{ID: "p", Config: domain.ProjectConfig{ReviewRounds: &one}}
	rec := domain.SessionRecord{ID: "s", ProjectID: "p"}
	first := domain.ReviewRun{PRURL: "pr", TargetSHA: "a", GithubReviewID: "r1", TriggerSource: domain.ReviewTriggerAgent, Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested}
	recheck := domain.ReviewRun{PRURL: "pr", TargetSHA: "b", TriggerSource: domain.ReviewTriggerAgent, Status: domain.ReviewRunRunning}
	comments := []domain.PullRequestComment{{ID: "person", ReviewID: "theirs"}}

	held := func(runs ...domain.ReviewRun) ([]domain.PullRequestComment, bool) {
		m := New(roundsStore{st, runs}, &fakeMessenger{})
		got, deferred, err := m.withoutHeldReviewComments(context.Background(), rec, "pr", comments)
		if err != nil {
			t.Fatal(err)
		}
		return got, deferred
	}
	if got, deferred := held(first, recheck); len(got) != 0 || !deferred {
		t.Fatalf("while the pass runs: %v deferred %v", got, deferred)
	}
	recheck.Status, recheck.Verdict, recheck.GithubReviewID = domain.ReviewRunCompleted, domain.VerdictApproved, "r2"
	if got, deferred := held(first, recheck); len(got) != 1 || deferred {
		t.Fatalf("after it ends: %v deferred %v", got, deferred)
	}
}
