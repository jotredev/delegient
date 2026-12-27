package domain

import (
	"testing"
	"time"
)

func TestReviewRoundOfNumbersARunsReviewOldestFirst(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// Newest first, as the store lists a session's runs, with a run of an
	// earlier review in between.
	runs := []ReviewRun{
		{ID: "r3", ReviewID: "rev", CreatedAt: at.Add(2 * time.Hour), Verdict: VerdictApproved},
		{ID: "old", ReviewID: "earlier", CreatedAt: at.Add(90 * time.Minute), Verdict: VerdictApproved},
		{ID: "r2", ReviewID: "rev", CreatedAt: at.Add(time.Hour), Verdict: VerdictChangesRequested},
		{ID: "r1", ReviewID: "rev", CreatedAt: at, Verdict: VerdictChangesRequested},
	}
	for id, want := range map[string]int{"r1": 1, "r2": 2, "r3": 3} {
		if got := ReviewRoundOf(runs, "rev", id); got != want {
			t.Errorf("round of %s = %d, want %d", id, got, want)
		}
	}
	if got := ReviewRoundOf(runs, "rev", "old"); got != 0 {
		t.Errorf("a run of another review has round %d, want 0", got)
	}
	if got := ReviewRoundOf(runs, "rev", "missing"); got != 0 {
		t.Errorf("an unknown run has round %d, want 0", got)
	}
}

func TestOrderReviewRoundsKeepsTheGivenOrderOnTies(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	runs := []ReviewRun{{ID: "b", ReviewID: "rev", CreatedAt: at, Verdict: VerdictApproved}, {ID: "a", ReviewID: "rev", CreatedAt: at, Verdict: VerdictApproved}}
	ordered := OrderReviewRounds(runs)
	if len(ordered) != 2 || ordered[0].ID != "b" || ordered[1].ID != "a" {
		t.Fatalf("ordered = %+v", ordered)
	}
	if runs[0].ID != "b" {
		t.Fatal("the input was reordered")
	}
}

func TestRoundsSkipRunsWithoutVerdict(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// Newest first: cancelled and failed runs carry no verdict.
	runs := []ReviewRun{
		{ID: "changes", ReviewID: "rev", CreatedAt: at.Add(3 * time.Hour), Verdict: VerdictChangesRequested},
		{ID: "cancelled", ReviewID: "rev", CreatedAt: at.Add(2 * time.Hour)},
		{ID: "approved", ReviewID: "rev", CreatedAt: at.Add(time.Hour), Verdict: VerdictApproved},
		{ID: "failed", ReviewID: "rev", CreatedAt: at},
	}
	// Order is by creation time: failed, approved, cancelled, changes.
	ordered := OrderReviewRounds(runs)
	if len(ordered) != 2 || ordered[0].ID != "approved" || ordered[1].ID != "changes" {
		t.Fatalf("ordered = %+v", ordered)
	}
	if got := ReviewRoundOf(runs, "rev", "approved"); got != 1 {
		t.Errorf("round of approved = %d, want 1", got)
	}
	if got := ReviewRoundOf(runs, "rev", "changes"); got != 2 {
		t.Errorf("round of changes = %d, want 2", got)
	}
	if got := ReviewRoundOf(runs, "rev", "failed"); got != 0 {
		t.Errorf("a run without a verdict has round %d, want 0", got)
	}
}
