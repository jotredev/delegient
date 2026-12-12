package review

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func promptRules() []domain.ReviewRuleCheck {
	return []domain.ReviewRuleCheck{
		{ID: "AGENTS.md:57", Kind: domain.ReviewRuleKindProject, Source: "AGENTS.md", SourceLine: 57, Text: "Do not modify merged migrations.", Status: domain.ReviewRuleStatusPending},
		{ID: domain.BuiltinTestsRuleID, Kind: domain.ReviewRuleKindBuiltin, Source: "delegient", Text: "The worker delivered the tests.", Status: domain.ReviewRuleStatusPending},
	}
}

func TestReviewTextsListsProjectRulesWithIdsAndSources(t *testing.T) {
	spec := launchSpec()
	spec.Rules = promptRules()
	prompt, _ := reviewTexts(spec)
	for _, want := range []string{
		"Project rules to verify (run run-1):",
		"- [AGENTS.md:57] (AGENTS.md) Do not modify merged migrations.",
		"- [delegient:tests] (delegient) The worker delivered the tests.",
		"Check every rule above, one by one, against the changed code at the queued commit",
		"Mark a rule passed when the change complies or does not touch what it governs",
		"Mark a rule failed when the change violates it",
		"If any rule fails, your verdict must be changes_requested even if everything else is fine",
		"For delegient:tests, fail the rule when behavior changed without tests in this PR",
		"--rule <rule-id>=<passed|failed>",
		"Pass --rule once for every rule id listed; a submission that omits any rule is rejected.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestReviewTextsRepeatsRulesPerQueuedRun(t *testing.T) {
	spec := launchSpec()
	spec.ReviewQueue = []ports.ReviewTask{
		{RunID: "run-1", PRURL: "https://github.com/o/r/pull/1", TargetSHA: "sha1", Rules: promptRules()},
		{RunID: "run-2", PRURL: "https://github.com/o/r/pull/2", TargetSHA: "sha2", Rules: promptRules()},
	}
	prompt, _ := reviewTexts(spec)
	for _, want := range []string{"Project rules to verify (run run-1):", "Project rules to verify (run run-2):"} {
		if strings.Count(prompt, want) != 1 {
			t.Fatalf("want exactly one %q:\n%s", want, prompt)
		}
	}
}

func TestReviewTextsOmitsRuleSectionWhenNoRules(t *testing.T) {
	prompt, _ := reviewTexts(launchSpec())
	for _, bad := range []string{"Project rules to verify", "--rule", "Pass --rule"} {
		if strings.Contains(prompt, bad) {
			t.Fatalf("prompt without rules must not contain %q:\n%s", bad, prompt)
		}
	}
}

func TestReviewTextsPutsRuleFlagsBeforeBodyForEveryHarness(t *testing.T) {
	for _, harness := range []domain.ReviewerHarness{domain.ReviewerClaudeCode, domain.ReviewerCodex, domain.ReviewerKiro, domain.ReviewerOpenCodeV2} {
		spec := launchSpec()
		spec.Harness = harness
		spec.Rules = promptRules()
		prompt, _ := reviewTexts(spec)
		if !strings.Contains(prompt, "--rule <rule-id>=<passed|failed> ... --body -") {
			t.Errorf("%s: rule flags must precede --body -:\n%s", harness, prompt)
		}
	}
}

func TestReviewSystemPromptRequiresFailedRulesAsChanges(t *testing.T) {
	_, system := reviewTexts(launchSpec())
	if !strings.Contains(system, "delegient:tests") {
		t.Fatalf("system prompt must explain the tests rule:\n%s", system)
	}
	if strings.Contains(system, "Missing tests, style preferences") {
		t.Fatalf("system prompt still excludes missing tests unconditionally:\n%s", system)
	}
	if !strings.Contains(system, "a failed project rule is always a required change") {
		t.Fatalf("system prompt must require failed rules as changes:\n%s", system)
	}
}
