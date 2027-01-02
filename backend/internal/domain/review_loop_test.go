package domain

import (
	"testing"
	"time"
)

func loopRun(sha, body string, source ReviewTriggerSource, verdict ReviewVerdict, at int) ReviewRun {
	return ReviewRun{PRURL: "u", TargetSHA: sha, Body: body, TriggerSource: source, Verdict: verdict, Harness: ReviewerCodex, CreatedAt: time.Unix(int64(at), 0)}
}

func TestReviewFindingsGrading(t *testing.T) {
	run := loopRun("a", "Changes.\n- [severe] a.go:1 loses data\n* [Minor] b.go:2 typo", ReviewTriggerAuto, VerdictChangesRequested, 1)
	got := ReviewFindings(run)
	if len(got) != 2 || !got[0].Severe || got[1].Severe || got[1].Text != "b.go:2 typo" {
		t.Fatalf("findings = %+v", got)
	}
	run.Body = "needs work"
	if got = ReviewFindings(run); !HasSevereFinding(got) {
		t.Fatalf("an ungraded rejection must be severe: %+v", got)
	}
	run.Body = "- [minor] nit"
	run.RuleChecks = []ReviewRuleCheck{{ID: BuiltinTestsRuleID, Status: ReviewRuleStatusFailed}}
	if !HasSevereFinding(ReviewFindings(run)) {
		t.Fatal("a failed rule must be severe")
	}
}

func TestReviewLoopStopsAtTheExactRound(t *testing.T) {
	for _, limit := range []int{1, 3, 5, 0} {
		var runs []ReviewRun
		for n := 1; n <= 8; n++ {
			runs = append(runs, loopRun(string(rune('a'+n)), "x", ReviewTriggerAuto, VerdictChangesRequested, n))
			want := limit > 0 && n > limit
			if got := LoopFor(runs, "u", limit).Exhausted(); got != want {
				t.Fatalf("limit %d after %d rejections: exhausted = %v", limit, n, got)
			}
		}
	}
}

func TestReviewLoopIgnoresManualAndRepeatedPasses(t *testing.T) {
	runs := []ReviewRun{
		loopRun("a", "x", ReviewTriggerAuto, VerdictChangesRequested, 1),
		loopRun("a", "x", ReviewTriggerAgent, VerdictChangesRequested, 2),
		loopRun("b", "x", ReviewTriggerManual, VerdictChangesRequested, 3),
	}
	if got := LoopFor(runs, "u", 1); got.Round != 1 || got.Exhausted() {
		t.Fatalf("loop = %+v", got)
	}
}
