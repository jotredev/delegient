package review

import (
	"regexp"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestReviewTextsIncludesMultiPRQueue(t *testing.T) {
	spec := launchSpec()
	spec.RunID = "run-2"
	spec.PRURL = "https://github.com/o/r/pull/2"
	spec.TargetSHA = "sha2"
	spec.ReviewIndex = 1
	spec.ReviewQueue = []ports.ReviewTask{
		{RunID: "run-1", PRURL: "https://github.com/o/r/pull/1", TargetSHA: "sha1"},
		{RunID: "run-2", PRURL: "https://github.com/o/r/pull/2", TargetSHA: "sha2"},
	}

	prompt, _ := reviewTexts(spec)
	for _, want := range []string{
		"Delegient created 2 review tasks",
		"Review every queued PR and record a result for each one",
		"Complete every review task in the queue autonomously",
		"Do not ask the user whether to continue to the next PR",
		"* 1. https://github.com/o/r/pull/1 (head commit sha1, run run-1)",
		"* 2. https://github.com/o/r/pull/2 (head commit sha2, run run-2)",
		"Do these steps in order for each PR",
		"skip it without retrying and continue with the next queued PR",
		"gh api --method POST repos/{owner}/{repo}/pulls/{number}/reviews --input - --jq '.id' <<'DELEGIENT_REVIEW_EOF'\n{",
		"delegient review submit --session mer-1 --run <run-id> --verdict <approved|changes_requested> --review-id <id-from-step-1> --body - <<'DELEGIENT_REVIEW_EOF'\n<your full review markdown>\nDELEGIENT_REVIEW_EOF\n",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// The worker hears about a review only through the reviewer's inline GitHub
// comments, each forwarded as a required change. Required findings must be
// inline, and optional suggestions must not be.
func TestReviewPromptRequiresInlineCommentsForRequiredChanges(t *testing.T) {
	prompt, system := reviewTexts(LaunchSpec{WorkerID: "mer-1", PRURL: "https://github.com/o/r/pull/1", TargetSHA: "sha1", RunID: "run-1"})
	if !strings.Contains(prompt, "implementation pull request(s) owned by worker session mer-1") || !strings.Contains(system, "implementation PRs owned by a worker") {
		t.Fatalf("native review prompts must identify their owned implementation scope:\n%s\n%s", prompt, system)
	}
	for _, want := range []string{
		"The worker receives only your inline comments, never the summary",
		"Put every finding that requires a change in \"comments\" as its own inline comment",
		"including design-level findings",
		"Leave optional or nice-to-have suggestions out of \"comments\"",
		"Omit \"comments\" only when nothing needs to change.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("review prompt missing %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(system, "Every finding that requires a change must be its own inline comment") {
		t.Fatalf("reviewer system prompt must require inline findings:\n%s", system)
	}
	if strings.Contains(prompt, "omit the field for a review with no inline comments") {
		t.Fatalf("review prompt still makes inline comments optional:\n%s", prompt)
	}
}

// Review text reaches the submit commands through a quoted heredoc, so the
// reviewer never shell-escapes it. Read-only sandboxes that cannot create a
// here-document temp file fall back to the printf pipe, and a failing submit
// is retried at most twice instead of looping.
func TestReviewPromptSubmitsThroughHeredocWithBoundedFallback(t *testing.T) {
	prompt, _ := reviewTexts(launchSpec())
	for _, want := range []string{
		"Do not shell-escape anything inside it",
		"Put the closing DELEGIENT_REVIEW_EOF alone on its own line with no indentation",
		"never write a line that is exactly DELEGIENT_REVIEW_EOF inside the review text",
		"cannot create a temp file for the here document",
		"`printf '%s' '<the same text>' | <the same command without the heredoc>`",
		"replace every single quote in the text with '\\''",
		"If step 1 produced no review id, leave out `--review-id <id-from-step-1>` entirely",
		"Do not retry a failing submit command more than twice",
		"If step 2 still fails, stop and report the command's error output",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("review prompt missing %q:\n%s", want, prompt)
		}
	}
	for _, stale := range []string{"do not use a heredoc", "Keep the JSON on one line", "--reviews -"} {
		if strings.Contains(prompt, stale) {
			t.Fatalf("review prompt still contains %q:\n%s", stale, prompt)
		}
	}
}

func TestSingleLineSubmitExamples(t *testing.T) {
	for _, harness := range []domain.ReviewerHarness{domain.ReviewerAider, domain.ReviewerKimchi, domain.ReviewerOpenCodeV2, domain.ReviewerCodex, domain.ReviewerKiro} {
		post, record, _ := reviewSubmitExamples(LaunchSpec{Harness: harness, WorkerID: "worker-1"}, false)
		if strings.HasSuffix(post, " | delegient review post-github") != (harness == domain.ReviewerOpenCodeV2) {
			t.Errorf("%s unexpected GitHub posting command: %q", harness, post)
		}
		for _, cmd := range []string{post, record} {
			if strings.Contains(cmd, "<<") || strings.Contains(cmd, "\n") || !strings.HasPrefix(cmd, "printf '%s'") {
				t.Errorf("%s expected single-line pipeline, got %q", harness, cmd)
			}
			if strings.Contains(cmd, " | base64 --decode | ") != (harness == domain.ReviewerKiro || harness == domain.ReviewerOpenCodeV2) {
				t.Errorf("%s unexpected encoding in %q", harness, cmd)
			}
		}
	}
}

// The submit command the prompt dictates, filled in the way the prompt says,
// must be one the reviewer's permission rules admit, with and without project
// rules, so the prompt and the permissions cannot drift apart again (#93).
func TestSubmitExampleIsAllowedByReviewerPermissions(t *testing.T) {
	rulesText := reviewRulesText(LaunchSpec{RunID: "run-1", Rules: []domain.ReviewRuleCheck{{ID: "AGENTS.md:57", Source: "AGENTS.md", Text: "x"}}})
	example := regexp.MustCompile(`for example --rule ('[^']*')`).FindStringSubmatch(rulesText)
	if example == nil {
		t.Fatalf("rules text has no quoted --rule example:\n%s", rulesText)
	}
	fill := strings.NewReplacer(
		"<run-id>", "run-1",
		"<approved|changes_requested>", "changes_requested",
		"<id-from-step-1>", "42",
		"<rule-id>=<passed|failed> ...", example[1]+" --rule 'delegient:tests=failed'",
		"<your full review markdown>", "Looks good.",
		"<base64 of review Markdown>", "TG9va3MgZ29vZC4=",
	)
	args := regexp.MustCompile(`delegient review submit --session worker-1 ` + ports.ReviewRunArgsPattern + `(?: <<|$)`)
	placeholder := regexp.MustCompile(`<[a-z]`)
	for _, withRules := range []bool{false, true} {
		for _, harness := range []domain.ReviewerHarness{domain.ReviewerClaudeCode, domain.ReviewerKiro} {
			_, record, _ := reviewSubmitExamples(LaunchSpec{Harness: harness, WorkerID: "worker-1"}, withRules)
			command := fill.Replace(record)
			if placeholder.MatchString(command) {
				t.Fatalf("%s (rules=%v): unfilled placeholder in %q", harness, withRules, command)
			}
			if strings.Contains(command, "--rule") != withRules {
				t.Fatalf("%s (rules=%v): unexpected --rule in %q", harness, withRules, command)
			}
			if !args.MatchString(command) {
				t.Errorf("%s (rules=%v): submit arguments not admitted: %q", harness, withRules, command)
			}
			if harness == domain.ReviewerClaudeCode && !claudecode.ReviewerSubmitCommandAllowed(command, "worker-1") {
				t.Errorf("claude-code (rules=%v): submit command not admitted: %q", withRules, command)
			}
		}
	}
}
