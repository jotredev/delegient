package review

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// RecordReviewRuleResults mirrors the sqlite store: it writes only while the
// run is launching or running, and rejects unknown rule ids without writing.
func (f *fakeStore) RecordReviewRuleResults(_ context.Context, runID string, results []domain.ReviewRuleResult) (bool, error) {
	if f.run.ID != runID {
		return false, nil
	}
	if f.run.Status != domain.ReviewRunLaunching && f.run.Status != domain.ReviewRunRunning {
		return false, nil
	}
	index := map[string]int{}
	for i, c := range f.run.RuleChecks {
		index[c.ID] = i
	}
	for _, r := range results {
		if _, ok := index[r.RuleID]; !ok {
			return false, domain.ErrInvalidReviewRule
		}
	}
	checks := append([]domain.ReviewRuleCheck(nil), f.run.RuleChecks...)
	for _, r := range results {
		checks[index[r.RuleID]].Status = r.Status
	}
	f.run.RuleChecks = checks
	f.ruleWrites++
	return true, nil
}

func ruleRun() domain.ReviewRun {
	return domain.ReviewRun{
		ID: "run-1", SessionID: "mer-1", PRURL: "pr1", TargetSHA: "sha1", Status: domain.ReviewRunRunning,
		RuleChecks: []domain.ReviewRuleCheck{
			{ID: "AGENTS.md:57", Kind: domain.ReviewRuleKindProject, Source: "AGENTS.md", SourceLine: 57, Text: "Do not edit merged migrations.", Status: domain.ReviewRuleStatusPending},
			{ID: domain.BuiltinTestsRuleID, Kind: domain.ReviewRuleKindBuiltin, Source: "delegient", Text: "Tests delivered.", Status: domain.ReviewRuleStatusPending},
		},
	}
}

func ruleStore() *fakeStore {
	return &fakeStore{ok: true, run: ruleRun(), prs: []domain.PullRequest{{URL: "pr1", HeadSHA: "sha1"}}}
}

func results(project, tests domain.ReviewRuleStatus) []domain.ReviewRuleResult {
	return []domain.ReviewRuleResult{
		{RuleID: "AGENTS.md:57", Status: project},
		{RuleID: domain.BuiltinTestsRuleID, Status: tests},
	}
}

func submitRules(st *fakeStore, verdict domain.ReviewVerdict, body string, rr []domain.ReviewRuleResult) ([]domain.ReviewRun, error) {
	return New(nil, st).SubmitMany(context.Background(), "mer-1", []SubmittedReview{{
		RunID: "run-1", Verdict: verdict, Body: body, RuleResults: rr,
	}})
}

func TestSubmitApprovedWithFailedRuleIsRecordedAsChangesRequested(t *testing.T) {
	st := ruleStore()
	runs, err := submitRules(st, domain.VerdictApproved, "Looks fine overall.", results(domain.ReviewRuleStatusFailed, domain.ReviewRuleStatusPassed))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	got := runs[0]
	if got.Verdict != domain.VerdictChangesRequested {
		t.Fatalf("verdict = %q, want changes_requested", got.Verdict)
	}
	for _, want := range []string{"Looks fine overall.", "## Project rules not met", "- [AGENTS.md:57] (AGENTS.md) Do not edit merged migrations."} {
		if !strings.Contains(got.Body, want) {
			t.Errorf("body missing %q:\n%s", want, got.Body)
		}
	}
	if strings.Contains(got.Body, "delegient:tests") {
		t.Errorf("passed rule must not be listed as failed:\n%s", got.Body)
	}
	if st.run.Verdict != domain.VerdictChangesRequested || st.run.RuleChecks[0].Status != domain.ReviewRuleStatusFailed || st.run.RuleChecks[1].Status != domain.ReviewRuleStatusPassed {
		t.Fatalf("stored run = %+v", st.run)
	}
	if got.RuleChecks[0].Status != domain.ReviewRuleStatusFailed {
		t.Fatalf("returned run must carry the settled statuses: %+v", got.RuleChecks)
	}
}

func TestSubmitRejectsMissingRuleResults(t *testing.T) {
	st := ruleStore()
	_, err := submitRules(st, domain.VerdictApproved, "ok", []domain.ReviewRuleResult{{RuleID: "AGENTS.md:57", Status: domain.ReviewRuleStatusPassed}})
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), domain.BuiltinTestsRuleID) {
		t.Fatalf("err = %v, want ErrInvalid naming the missing rule", err)
	}
	if st.run.Status != domain.ReviewRunRunning || st.ruleWrites != 0 {
		t.Fatalf("run must stay running with no writes: %+v writes=%d", st.run, st.ruleWrites)
	}
}

func TestSubmitRejectsUnknownRuleID(t *testing.T) {
	st := ruleStore()
	rr := append(results(domain.ReviewRuleStatusPassed, domain.ReviewRuleStatusPassed), domain.ReviewRuleResult{RuleID: "nope:1", Status: domain.ReviewRuleStatusPassed})
	_, err := submitRules(st, domain.VerdictApproved, "ok", rr)
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "nope:1") {
		t.Fatalf("err = %v", err)
	}
	if st.run.Status != domain.ReviewRunRunning {
		t.Fatalf("run must stay running: %+v", st.run)
	}
}

func TestSubmitRejectsPendingOrDuplicateRuleResults(t *testing.T) {
	for name, rr := range map[string][]domain.ReviewRuleResult{
		"pending":   results(domain.ReviewRuleStatusPending, domain.ReviewRuleStatusPassed),
		"duplicate": append(results(domain.ReviewRuleStatusPassed, domain.ReviewRuleStatusPassed), domain.ReviewRuleResult{RuleID: "AGENTS.md:57", Status: domain.ReviewRuleStatusPassed}),
	} {
		t.Run(name, func(t *testing.T) {
			st := ruleStore()
			if _, err := submitRules(st, domain.VerdictApproved, "ok", rr); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
			if st.run.Status != domain.ReviewRunRunning {
				t.Fatalf("run must stay running")
			}
		})
	}
}

func TestSubmitApprovedWhenAllRulesPass(t *testing.T) {
	st := ruleStore()
	runs, err := submitRules(st, domain.VerdictApproved, "all good", results(domain.ReviewRuleStatusPassed, domain.ReviewRuleStatusPassed))
	if err != nil {
		t.Fatal(err)
	}
	if runs[0].Verdict != domain.VerdictApproved || runs[0].Body != "all good" || !runs[0].RulesAllPassed() {
		t.Fatalf("run = %+v", runs[0])
	}
}

func TestSubmitLegacyRunWithoutRulesBehavesAsBefore(t *testing.T) {
	st := &fakeStore{ok: true, run: domain.ReviewRun{ID: "run-1", SessionID: "mer-1", PRURL: "pr1", TargetSHA: "sha1", Status: domain.ReviewRunRunning}, prs: []domain.PullRequest{{URL: "pr1", HeadSHA: "sha1"}}}
	runs, err := submitRules(st, domain.VerdictApproved, "ok", nil)
	if err != nil || runs[0].Verdict != domain.VerdictApproved {
		t.Fatalf("runs=%+v err=%v", runs, err)
	}
	// Stray rule results on a legacy run are ignored rather than rejected.
	st.run.Status, st.run.Verdict = domain.ReviewRunRunning, domain.VerdictNone
	if _, err := submitRules(st, domain.VerdictApproved, "ok", results(domain.ReviewRuleStatusFailed, domain.ReviewRuleStatusFailed)); err != nil {
		t.Fatalf("legacy run with stray results: %v", err)
	}
	if st.run.Verdict != domain.VerdictApproved {
		t.Fatalf("legacy run must not be coerced: %+v", st.run)
	}
}

func TestSubmitResubmissionOfCoercedRunIsIdempotent(t *testing.T) {
	st := ruleStore()
	rr := results(domain.ReviewRuleStatusFailed, domain.ReviewRuleStatusPassed)
	first, err := submitRules(st, domain.VerdictApproved, "Looks fine overall.", rr)
	if err != nil {
		t.Fatal(err)
	}
	second, err := submitRules(st, domain.VerdictApproved, "Looks fine overall.", rr)
	if err != nil {
		t.Fatalf("retry of a coerced submission must be accepted: %v", err)
	}
	if second[0].Verdict != first[0].Verdict || second[0].Body != first[0].Body {
		t.Fatalf("retry changed the recorded result: %+v vs %+v", first[0], second[0])
	}
	// A genuinely different outcome is still rejected.
	if _, err := submitRules(st, domain.VerdictApproved, "Looks fine overall.", results(domain.ReviewRuleStatusPassed, domain.ReviewRuleStatusPassed)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("different verdict after completion err = %v, want ErrInvalid", err)
	}
}

func TestSubmitMissingTestsRuleBlocksApproval(t *testing.T) {
	st := ruleStore()
	runs, err := submitRules(st, domain.VerdictApproved, "", results(domain.ReviewRuleStatusPassed, domain.ReviewRuleStatusFailed))
	if err != nil {
		t.Fatal(err)
	}
	if runs[0].Verdict != domain.VerdictChangesRequested || !strings.Contains(runs[0].Body, "[delegient:tests]") {
		t.Fatalf("run = %+v", runs[0])
	}
	if strings.HasPrefix(runs[0].Body, "\n") {
		t.Fatalf("empty reviewer body must not leave a leading blank: %q", runs[0].Body)
	}
}
