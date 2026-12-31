package sessionmanager

import (
	"strings"
	"testing"
)

func orchestratorPromptFor(project promptProject) string {
	return buildSystemPromptText(systemPromptConfig{Role: sessionPromptRoleOrchestrator, Project: project})
}

func TestOrchestratorPrompt_IssueFlowSectionForGitHubProject(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Name: "Mercury", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	for _, want := range []string{
		"## Issue Flow",
		"only when something will be executed",
		"Questions, exploration and design open no issue",
		"An issue the person provides",
		"feat/<n>-<slug>",
		"fix/<n>-<slug>",
		"latest `main`",
		"as a draft",
		"Closes #<parent>",
		"--issue <sub-issue> --base <issue-branch>",
		"tests of its own part",
		"end-to-end",
		"delegient pr merge-sub",
		"merge commit",
		"never merge into `main`",
		"SUB_PR_NO_CHECKS",
		"tell the person",
		"delegient pr sync",
		"never rebase",
		"sync sub-issue",
		"Never add AI attribution",
		"never merge the final PR",
		"independent bug",
		"project's and the person's rules override",
		"git/refs",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
}

func TestOrchestratorPrompt_IssueFlowNamesUnresolvedDefaultBranchGenerically(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r"})
	if !strings.Contains(got, "## Issue Flow") || !strings.Contains(got, "latest default branch") {
		t.Fatalf("auto default branch should read generically:\n%s", got)
	}
}

func TestOrchestratorPrompt_NoGitHubProjectSkipsIssueFlowAndWarnsOnce(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Name: "Mercury"})
	if !strings.Contains(got, "no GitHub remote") || !strings.Contains(got, "tell the person once") {
		t.Fatalf("no-GitHub prompt must say so once:\n%s", got)
	}
	for _, unwanted := range []string{"delegient pr merge-sub", "## Issue Flow", "delegient pr sync"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("no-GitHub prompt must not contain %q", unwanted)
		}
	}
}

func TestOrchestratorPrompt_NeverMergesIntoTheDefaultBranch(t *testing.T) {
	for _, project := range []promptProject{
		{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"},
		{ID: "mer"},
	} {
		got := orchestratorPromptFor(project)
		if strings.Contains(got, "Do not merge unless explicitly asked") {
			t.Fatalf("the old permissive merge line is still present:\n%s", got)
		}
		if !strings.Contains(got, "never merge into the default branch") {
			t.Fatalf("prompt must forbid merging into the default branch:\n%s", got)
		}
	}
}

func TestBuildTaskPrompt_BaseBranchTellsWorkerToIncludeTestsAndNotMerge(t *testing.T) {
	got := buildTaskPrompt(taskPromptConfig{Role: sessionPromptRoleWorker, Prompt: "Add search", BaseBranch: "feat/19-x"})
	for _, want := range []string{
		"against `feat/19-x`",
		"don't merge",
		"tests for your part",
		"`Refs #<n>`",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "Closes") && !strings.Contains(got, "not `Closes") {
		t.Fatalf("a sub-PR must reference its issue, not close it: %q", got)
	}
}

func TestOrchestratorPrompt_SubIssueBodyHeadingsAndPlanRegistration(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Name: "Mercury", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	for _, want := range []string{
		"- One sub-issue per part and worker, created as a native GitHub sub-issue of the parent. Write its body with exactly these headings, in this order: `## Goal`, `## Context`, `## May touch` (one file or folder per bullet), `## Must not touch` (one per bullet, with the reason), `## Acceptance criteria` (one per bullet, each followed by ` — checked by: <how>`), `## Delivery` (one bullet per thing to hand over). Write the content in the person's language.\n" +
			"- Before spawning the first worker, register the plan with each sub-issue, its agent, model and effort, and register it again whenever it changes.\n" +
			"- Launch each worker with `delegient spawn",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "each with its scope, the files you expect it to touch") {
		t.Fatal("the old sub-issue bullet is still present")
	}
}

func TestOrchestratorPrompt_OneReviewOnTheFinalPR(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	for _, want := range []string{
		"### One review, at the end",
		"merged into the issue branch once its CI passed and it has no conflicts, with no reviewer",
		"With every piece merged and the branch in sync",
		"git fetch origin",
		"delegient review trigger --pr <final-pr-url>",
		"delegient session restore <worker-session-id>",
		"once per batch",
		"sync and mark the final PR ready",
		"Only if no CI runs them",
		"`finalPrUrl`",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"the reviewer approved the current head", "its reviewer rejects the PR without them"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("orchestrator prompt still asks for a reviewer per part: %q", unwanted)
		}
	}
}

// One worker and one PR is the normal case and comes first; splitting is the
// exception, with at most 3 independent parts.
func TestOrchestratorPrompt_OneWorkerOnePRComesFirst(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	normal := strings.Index(got, "### One worker, one PR (the normal case)")
	split := strings.Index(got, "### Splitting into parts (the exception)")
	if normal < 0 || split < normal {
		t.Fatalf("the normal case must come before the split (%d, %d):\n%s", normal, split, got)
	}
	for _, want := range []string{
		"no issue branch and no sub-issues",
		"`delegient workflow plan put --file <plan.json>`",
		"`subIssue.number` is the issue's number",
		"Leave `issue.branch` and `finalPrUrl` out",
		"register the plan again adding `finalPrUrl`",
		"--issue <n>`, without `--base`",
		"`Closes #<n>`",
		"An issue of another repository is `owner/repo#<n>` (or its URL) in `--issue` and `Closes`, with its text in the node's `brief.body`",
		"If the project has no CI",
		"saying no CI ran",
		"Pending checks are still waited for",
		"one review, requested as soon as the PR is ready, without waiting for CI",
		"delegient review trigger <worker-session-id>",
		"a CI failure also goes to its worker",
		"review approved and CI is green, tell the person",
	} {
		if !strings.Contains(got[normal:split], want) {
			t.Fatalf("normal case missing %q:\n%s", want, got[normal:split])
		}
	}
	if want := "A bug that the work of an issue in progress caused or left out goes to the worker of that work"; !strings.Contains(got, want) {
		t.Fatalf("prompt missing %q:\n%s", want, got)
	}
	for _, want := range []string{"full references for another repository", "tell the person no CI ran", "3 at most", "none depending on another", "end-to-end tests included"} {
		if !strings.Contains(got[split:], want) {
			t.Fatalf("split rules missing %q:\n%s", want, got[split:])
		}
	}
	for _, unwanted := range []string{"Depends on #", "A dependent sub-issue", "separate test worker", "there is no separate command to create them. Never"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("orchestrator prompt still has %q", unwanted)
		}
	}
}

func TestOrchestratorPrompt_DoesNotStopToAskWhileWorkCanAdvance(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r"})
	for _, want := range []string{
		"question tool",
		"Never end a turn with a plain-text question",
		"do not open it while anything can move forward or workers are running",
		"as a statement",
		"blocks everything",
		"all pending ones in one question",
		"before starting",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("question rule missing %q:\n%s", want, got)
		}
	}
}

func TestWorkerPrompt_RunsOnlyTheTestsOfWhatItTouched(t *testing.T) {
	got := buildSystemPromptText(systemPromptConfig{Role: sessionPromptRoleWorker, Project: promptProject{ID: "mer", Repo: "https://github.com/o/r", WorkersRequestReview: true}})
	for _, want := range []string{
		"only the tests of the packages and files you touched",
		"the linter on what you touched",
		"The pull request's CI runs the full suites once",
		"no CI that runs them",
		"Project rules and the person override",
		"`Closes #<n>`",
		"`Closes owner/repo#<n>` if the issue is in another repository",
		"do not wait for CI",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("worker prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "checks you can run locally pass") {
		t.Fatalf("worker prompt still asks for every local check:\n%s", got)
	}
}

func TestBuildTaskPrompt_BaseBranchAsksForNoReviewOfThePart(t *testing.T) {
	cfg := taskPromptConfig{Role: sessionPromptRoleWorker, Prompt: "Add search", BaseBranch: "feat/19-x", IssuePart: true}
	got := buildTaskPrompt(cfg)
	if !strings.Contains(got, "Do not request a built-in review of this pull request") || strings.Contains(got, "a reviewer rejects it") {
		t.Fatalf("part prompt = %q", got)
	}
	cfg.IssuePart = false
	stacked := buildTaskPrompt(cfg)
	if strings.Contains(stacked, "Do not request") || !strings.Contains(stacked, "in the same pull request: a reviewer rejects it without them.") {
		t.Fatalf("stacked prompt = %q", stacked)
	}
}

// The templates are raw strings, where an escape is printed as written.
func TestPrompts_HaveNoLiteralEscapedNewline(t *testing.T) {
	for _, project := range []promptProject{
		{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"},
		{ID: "mer", Repo: "https://github.com/o/r", WorkersRequestReview: true, WorkerLimitUnlimited: true},
		{ID: "mer"},
	} {
		for _, role := range []sessionPromptRole{sessionPromptRoleOrchestrator, sessionPromptRoleWorker} {
			got := buildSystemPromptText(systemPromptConfig{Role: role, Project: project, OrchestratorSessionID: "mer-1"})
			if i := strings.Index(got, `\n`); i >= 0 {
				t.Errorf("%s prompt prints a literal escape: %q", role, got[max(0, i-60):min(len(got), i+60)])
			}
		}
	}
}
