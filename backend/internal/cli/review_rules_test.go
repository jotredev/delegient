package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestReviewSubmitSendsRuleFlags(t *testing.T) {
	cfg := setReviewEnv(t)
	srv, capture := reviewServer(t, http.StatusOK, `{"review":{"id":"run-1","verdict":"approved"}}`)
	writeRunFileFor(t, cfg, srv)

	_, errOut, err := executeCLI(t, aliveDeps(),
		"review", "submit", "mer-1", "--run", "run-1", "--verdict", "approved",
		"--rule", "AGENTS.md:57=passed", "--rule", "delegient:tests=failed")
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr=%s", err, errOut)
	}
	var req submitReviewRequest
	if err := json.Unmarshal([]byte(capture.body), &req); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	want := []submitRuleCheck{{RuleID: "AGENTS.md:57", Status: "passed"}, {RuleID: "delegient:tests", Status: "failed"}}
	if len(req.RuleChecks) != 2 || req.RuleChecks[0] != want[0] || req.RuleChecks[1] != want[1] {
		t.Fatalf("ruleChecks = %+v, want %+v", req.RuleChecks, want)
	}
}

func TestReviewSubmitRejectsMalformedRuleFlag(t *testing.T) {
	for _, bad := range []string{"no-equals", "=passed", "AGENTS.md:57=maybe", "AGENTS.md:57="} {
		t.Run(bad, func(t *testing.T) {
			cfg := setReviewEnv(t)
			srv, capture := reviewServer(t, http.StatusOK, `{"review":{"id":"run-1","verdict":"approved"}}`)
			writeRunFileFor(t, cfg, srv)
			_, _, err := executeCLI(t, aliveDeps(),
				"review", "submit", "mer-1", "--run", "run-1", "--verdict", "approved", "--rule", bad)
			var usage usageError
			if !errors.As(err, &usage) {
				t.Fatalf("err = %v, want usageError", err)
			}
			if capture.path == "/api/v1/sessions/mer-1/reviews/submit" {
				t.Fatalf("nothing may be submitted for a malformed flag, got %s", capture.body)
			}
		})
	}
}

func TestReviewSubmitRuleFlagConflictsWithReviewsFlag(t *testing.T) {
	cfg := setReviewEnv(t)
	srv, _ := reviewServer(t, http.StatusOK, `{"reviews":[{"id":"run-1","verdict":"approved"}]}`)
	writeRunFileFor(t, cfg, srv)
	deps := aliveDeps()
	deps.In = strings.NewReader(`[{"runId":"run-1","verdict":"approved"}]`)
	_, _, err := executeCLI(t, deps, "review", "submit", "mer-1", "--reviews", "-", "--rule", "a=passed")
	var usage usageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), "--rule") {
		t.Fatalf("err = %v, want usageError mentioning --rule", err)
	}
}

func TestReviewSubmitBatchCarriesRuleChecksPerItem(t *testing.T) {
	cfg := setReviewEnv(t)
	srv, capture := reviewServer(t, http.StatusOK, `{"reviews":[{"id":"run-1","verdict":"approved"}]}`)
	writeRunFileFor(t, cfg, srv)
	deps := aliveDeps()
	deps.In = strings.NewReader(`[{"runId":"run-1","verdict":"approved","ruleChecks":[{"ruleId":"a","status":"passed"}]}]`)
	if _, errOut, err := executeCLI(t, deps, "review", "submit", "mer-1", "--reviews", "-"); err != nil {
		t.Fatalf("unexpected error: %v\nstderr=%s", err, errOut)
	}
	var req submitReviewRequest
	if err := json.Unmarshal([]byte(capture.body), &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Reviews) != 1 || len(req.Reviews[0].RuleChecks) != 1 || req.Reviews[0].RuleChecks[0].RuleID != "a" {
		t.Fatalf("reviews = %+v", req.Reviews)
	}
}

func TestReviewSubmitReportsCoercedVerdict(t *testing.T) {
	cfg := setReviewEnv(t)
	srv, _ := reviewServer(t, http.StatusOK, `{"review":{"id":"run-1","verdict":"changes_requested","ruleChecks":[{"id":"a","status":"failed"},{"id":"b","status":"passed"},{"id":"c","status":"failed"}]}}`)
	writeRunFileFor(t, cfg, srv)

	out, errOut, err := executeCLI(t, aliveDeps(),
		"review", "submit", "mer-1", "--run", "run-1", "--verdict", "approved",
		"--rule", "a=failed", "--rule", "b=passed", "--rule", "c=failed")
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr=%s", err, errOut)
	}
	want := "recorded changes_requested review for mer-1 (2 rule(s) failed; recorded as changes_requested)"
	if !strings.Contains(out, want) {
		t.Fatalf("output = %q, want it to contain %q", out, want)
	}
}

func TestReviewSubmitOutputUnchangedWhenVerdictMatches(t *testing.T) {
	cfg := setReviewEnv(t)
	srv, _ := reviewServer(t, http.StatusOK, `{"review":{"id":"run-1","verdict":"approved","ruleChecks":[{"id":"a","status":"passed"}]}}`)
	writeRunFileFor(t, cfg, srv)
	out, _, err := executeCLI(t, aliveDeps(), "review", "submit", "mer-1", "--run", "run-1", "--verdict", "approved", "--rule", "a=passed")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "recorded approved review for mer-1" {
		t.Fatalf("output = %q", out)
	}
}
