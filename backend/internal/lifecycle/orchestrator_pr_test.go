package lifecycle

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func orchestratorWithPR(t *testing.T) (*Manager, *fakeStore, *fakeMessenger) {
	t.Helper()
	m, st, msg := newManager()
	rec := working("orch")
	rec.Kind = domain.KindOrchestrator
	st.sessions["orch"] = rec
	st.prs["orch"] = []domain.PullRequest{{URL: "pr1", SessionID: "orch"}}
	return m, st, msg
}

func TestOrchestratorIsNeverEndedByItsFinalPR(t *testing.T) {
	for name, tc := range map[string]struct {
		pr  domain.PullRequest
		obs ports.PRObservation
	}{
		"merged":                      {domain.PullRequest{URL: "pr1", Merged: true}, ports.PRObservation{Fetched: true, URL: "pr1", Merged: true}},
		"closed after another merged": {domain.PullRequest{URL: "pr1", Merged: true}, ports.PRObservation{Fetched: true, URL: "pr1", Closed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			m, st, _ := newManager()
			terminator := &fakeCompletionTerminator{}
			m.SetCompletionTerminator(terminator)
			rec := exited("orch")
			rec.Kind, rec.TerminateOnPRMerge = domain.KindOrchestrator, true
			st.sessions["orch"] = rec
			st.prs["orch"] = []domain.PullRequest{tc.pr}
			if err := m.ApplyPRObservation(ctx, "orch", tc.obs); err != nil {
				t.Fatal(err)
			}
			if terminator.calls != 0 || st.sessions["orch"].IsTerminated {
				t.Fatalf("orchestrator ended: calls=%d session=%+v", terminator.calls, st.sessions["orch"])
			}
		})
	}
}

// Delivery with a split issue: nothing about the final PR reaches the
// orchestrator; Delegient launches a worker for it.
func TestFinalPRFeedbackNeverReachesTheOrchestrator(t *testing.T) {
	m, st, msg := orchestratorWithPR(t)
	st.comments["pr1"] = []domain.PullRequestComment{
		{ID: "1", ThreadID: "T1", Author: "alice", File: "foo.go", Line: 12, Body: "fix this", AutoInjectReview: true},
	}
	st.reviews["pr1"] = []domain.PullRequestReview{
		{ID: "r1", Author: "alice", State: domain.ReviewChangesRequest, Body: "handle the error", AutoInjectReview: true},
	}
	o := ports.PRObservation{
		Fetched: true, URL: "pr1", CI: domain.CIFailing, Mergeability: domain.MergeConflicting, Review: domain.ReviewChangesRequest,
		Checks: []ports.PRCheckObservation{{Name: "build", Status: domain.PRCheckFailed}},
	}
	for range 2 {
		if err := m.ApplyPRObservation(ctx, "orch", o); err != nil {
			t.Fatal(err)
		}
	}
	if len(msg.msgs) != 0 {
		t.Fatalf("orchestrator received feedback: %v", msg.msgs)
	}
}

// Only a review the person had the orchestrator ask for reports back to it.
func TestRequestedReviewTellsTheOrchestratorToOnlyRelayIt(t *testing.T) {
	m, st, msg := newNoticeManager(t)
	rec := working("w-1")
	rec.Kind = domain.KindOrchestrator
	st.sessions["w-1"] = rec
	st.runs = []domain.ReviewRun{doneRun("run-1", domain.ReviewRunCompleted, domain.VerdictChangesRequested, "555", "")}
	st.reviews[donePR] = []domain.PullRequestReview{observedReview("555")}
	for range 2 {
		if err := m.DeliverReviewDoneNotices(ctx, "w-1"); err != nil {
			t.Fatal(err)
		}
	}
	if len(msg.msgs) != 1 || !strings.Contains(msg.msgs[0], "do nothing else about it") || strings.Contains(msg.msgs[0], "hand each finding") {
		t.Fatalf("messages = %q", msg.msgs)
	}
}
