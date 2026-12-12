package store_test

import (
	"context"
	"testing"
	"time"
)

func TestTransitionReviewerSegmentLane(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	if err := s.TransitionReviewerSegment(ctx, id, "rev1", "", wfNow); err != nil {
		t.Fatal(err)
	}
	if segs, _ := s.ListWorkflowSegments(ctx, plan.ID); len(segs) != 0 {
		t.Fatalf("closing a missing lane must write nothing: %+v", segs)
	}
	for i := 0; i < 3; i++ {
		if err := s.TransitionReviewerSegment(ctx, id, "rev1", "reviewing", wfNow.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	segs, _ := s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 1 || segs[0].SubjectKind != "reviewer" || segs[0].EndedAt != nil {
		t.Fatalf("idempotent open expected: %+v", segs)
	}
	if err := s.TransitionReviewerSegment(ctx, id, "rev1", "", wfNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	segs, _ = s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 1 || segs[0].EndedAt == nil {
		t.Fatalf("lane must close: %+v", segs)
	}
	active, err := s.ListActiveWorkflowPlans(ctx)
	if err != nil || len(active) != 1 || active[0].ID != plan.ID {
		t.Fatalf("active plans = %+v %v", active, err)
	}
}
