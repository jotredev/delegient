package workflow

import (
	"context"
	"reflect"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// commentSrc adds the optional comment read to srcFake.
type commentSrc struct {
	*srcFake
	comments map[string][]domain.PullRequestComment
}

func (c commentSrc) ListPRComments(_ context.Context, url string) ([]domain.PullRequestComment, error) {
	return c.comments[url], nil
}

func TestSnapshotLinksThreadsToGithubReviews(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{{ID: "a", WorkerSessionID: "wa"}}}
	base := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusReviewPending)},
		prs:      map[domain.SessionID][]domain.PRFacts{"wa": {{URL: "pa", TargetBranch: "feat/19"}}},
		review:   map[domain.SessionID]domain.Review{"wa": {ID: "rev"}},
		runs:     map[domain.SessionID][]domain.ReviewRun{"wa": {{ID: "r1", ReviewID: "rev"}}},
	}
	src := commentSrc{srcFake: base, comments: map[string][]domain.PullRequestComment{"pa": {
		{ID: "c1", ThreadID: "T1", ReviewID: "9001"},
		{ID: "c2", ThreadID: "T1", ReviewID: "9001"},
		{ID: "c3", ThreadID: "T2", ReviewID: "9001"},
		{ID: "c4", ThreadID: "T3", ReviewID: "9002"},
		{ID: "c5", ThreadID: "", ReviewID: "9001"},
		{ID: "c6", ThreadID: "T4", ReviewID: ""},
	}}}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[0], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"9001": {"T1", "T2"}, "9002": {"T3"}}
	if !reflect.DeepEqual(snap.ThreadsByReview, want) {
		t.Fatalf("threads by review = %v, want %v", snap.ThreadsByReview, want)
	}
	// A source without the comment read leaves the link empty rather than failing.
	snap, err = NewSnapshotReader(base).Snapshot(context.Background(), plan.Nodes[0], plan, false)
	if err != nil || len(snap.ThreadsByReview) != 0 {
		t.Fatalf("err=%v threads=%v", err, snap.ThreadsByReview)
	}
}
