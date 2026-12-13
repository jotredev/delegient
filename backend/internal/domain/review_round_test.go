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
		{ID: "r3", ReviewID: "rev", CreatedAt: at.Add(2 * time.Hour)},
		{ID: "old", ReviewID: "earlier", CreatedAt: at.Add(90 * time.Minute)},
		{ID: "r2", ReviewID: "rev", CreatedAt: at.Add(time.Hour)},
		{ID: "r1", ReviewID: "rev", CreatedAt: at},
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
	runs := []ReviewRun{{ID: "b", ReviewID: "rev", CreatedAt: at}, {ID: "a", ReviewID: "rev", CreatedAt: at}}
	ordered := OrderReviewRounds(runs)
	if len(ordered) != 2 || ordered[0].ID != "b" || ordered[1].ID != "a" {
		t.Fatalf("ordered = %+v", ordered)
	}
	if runs[0].ID != "b" {
		t.Fatal("the input was reordered")
	}
}
