package domain

import "sort"

// OrderReviewRounds returns one review's runs as rounds: only the runs that
// reached a verdict, oldest first, runs created at the same instant in the
// order given. A failed or cancelled run is not a round. Round N is the Nth
// verdict. The
// workflow panels and the worker's delivered corrections number rounds this
// way, so both name the same round for one review run.
func OrderReviewRounds(runs []ReviewRun) []ReviewRun {
	ordered := make([]ReviewRun, 0, len(runs))
	for _, run := range runs {
		if run.Verdict != VerdictNone {
			ordered = append(ordered, run)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].CreatedAt.Before(ordered[j].CreatedAt) })
	return ordered
}

// ReviewRoundOf returns the round of runID among the runs of reviewID, or 0
// when the run is not one of them.
func ReviewRoundOf(runs []ReviewRun, reviewID, runID string) int {
	var review []ReviewRun
	for _, run := range runs {
		if run.ReviewID == reviewID {
			review = append(review, run)
		}
	}
	for i, run := range OrderReviewRounds(review) {
		if run.ID == runID {
			return i + 1
		}
	}
	return 0
}
