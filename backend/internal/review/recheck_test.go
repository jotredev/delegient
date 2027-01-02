package review

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestReviewRecheck_ReviewerGetsOnlyCorrectionsAndPreviousErrors(t *testing.T) {
	first := domain.ReviewRun{ID: "r1", PRURL: "pr", TargetSHA: "a", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, Body: "- [severe] loses data\n- [minor] typo"}
	next := domain.ReviewRun{ID: "r2", PRURL: "pr", TargetSHA: "b", Status: domain.ReviewRunQueued, TriggerSource: domain.ReviewTriggerAgent}

	queue := reviewQueue([]domain.ReviewRun{next}, first, next)
	if queue[0].SinceSHA != "a" {
		t.Fatalf("since = %q", queue[0].SinceSHA)
	}
	text := reviewRecheckText(LaunchSpec{ReviewQueue: queue})
	for _, want := range []string{"re-check of corrections", "loses data", "typo", "Do not report errors in code the corrections did not touch"} {
		if !strings.Contains(text, want) {
			t.Errorf("re-check text lacks %q:\n%s", want, text)
		}
	}

	next.TriggerSource = domain.ReviewTriggerManual
	full := reviewQueue([]domain.ReviewRun{next}, first, next)
	if full[0].SinceSHA != "" || reviewRecheckText(LaunchSpec{ReviewQueue: full}) != "" {
		t.Fatalf("a pass a person asked for is a full one: %+v", full[0])
	}
}
