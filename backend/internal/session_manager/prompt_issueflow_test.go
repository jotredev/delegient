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
		"never merge into `main`",
		"tell the person",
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
			"- Before spawning the first worker, register the plan with each sub-issue, its agent, model, effort and `dependsOn`, and register it again whenever it changes.\n" +
			"- Launch every worker at once with `delegient spawn",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "each with its scope, the files you expect it to touch") {
		t.Fatal("the old sub-issue bullet is still present")
	}
}

func TestOrchestratorPrompt_DelegientFollowsTheSplitIssue(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	for _, want := range []string{
		"Delegient joins the parts into the issue branch",
		"reviews the final PR once",
		"sends corrections to a new worker with its own sub-issue",
		"`Closes #<parent>, #<sub-issue>, ...`",
		"`finalPrUrl`",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
}

// One worker and one PR is the normal case and comes first; splitting comes
// after, into independent parts only.
func TestOrchestratorPrompt_OneWorkerOnePRComesFirst(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	normal := strings.Index(got, "### One worker, one PR (the normal case)")
	split := strings.Index(got, "### Splitting into parts")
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
		"automatic review off",
		"go straight to that worker",
		"tell the person the PR is ready",
	} {
		if !strings.Contains(got[normal:split], want) {
			t.Fatalf("normal case missing %q:\n%s", want, got[normal:split])
		}
	}
	if want := "A bug that the work of an issue in progress caused or left out goes to the worker of that work"; !strings.Contains(got, want) {
		t.Fatalf("prompt missing %q:\n%s", want, got)
	}
	for _, want := range []string{"full references for another repository", "only into independent parts", "end-to-end tests included", "declare that with `dependsOn`"} {
		if !strings.Contains(got[split:], want) {
			t.Fatalf("split rules missing %q:\n%s", want, got[split:])
		}
	}
	for _, unwanted := range []string{"Depends on #", "separate test worker", "there is no separate command to create them. Never"} {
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
	got := buildSystemPromptText(systemPromptConfig{Role: sessionPromptRoleWorker, Project: promptProject{ID: "mer", Repo: "https://github.com/o/r", AutoReview: true}})
	for _, want := range []string{
		"only the tests of the packages and files you touched",
		"the linter on what you touched",
		"The pull request's CI runs the full suites once",
		"no CI that runs them",
		"Project rules and the person override",
		"`Closes #<n>`",
		"`Closes owner/repo#<n>` if the issue is in another repository",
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

func TestOrchestratorPrompt_OnlyLaunchesAndTellsThePersonAtTheEnd(t *testing.T) {
	for _, autoReview := range []bool{true, false} {
		got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", AutoReview: autoReview})
		for _, want := range []string{
			"You have two moments: launching the workers, and telling the human at the end",
			"never pass review findings, CI failures or conflicts to a worker",
			"Delegient sends you one message when the work is ready",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("autoReview=%v: missing %q", autoReview, want)
			}
		}
		for _, gone := range []string{
			"Route CI failures and review comments",
			"send the failing output to the responsible worker",
			"send the review findings to that implementation worker",
			"Hand each finding to the worker",
			"pr merge-sub",
			"pr sync",
			"gh pr ready",
			"requested as soon as the PR is ready",
		} {
			if strings.Contains(got, gone) {
				t.Errorf("autoReview=%v: still says %q", autoReview, gone)
			}
		}
	}
}

func TestOrchestratorPrompt_SplitsUpToTheWorkerLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		project promptProject
		want    string
		split   bool
	}{
		"one":       {promptProject{WorkerLimit: 1}, "never split an issue", false},
		"five":      {promptProject{WorkerLimit: 5}, "Split into at most 5 parts", true},
		"default":   {promptProject{}, "Split into at most 5 parts", true},
		"unlimited": {promptProject{WorkerLimitUnlimited: true}, "Split into as many parts as the work really has", true},
	} {
		t.Run(name, func(t *testing.T) {
			tc.project.ID, tc.project.Repo = "mer", "https://github.com/o/r"
			got := orchestratorPromptFor(tc.project)
			if !strings.Contains(got, tc.want) || strings.Contains(got, "only into independent parts") != tc.split {
				t.Fatalf("split rule, want %q:\n%s", tc.want, got)
			}
			if strings.Contains(got, "3 at most") || strings.Contains(got, "%!") || strings.Contains(got, "{{") {
				t.Fatalf("template left something behind:\n%s", got)
			}
		})
	}
}

// The templates are raw strings, where an escape is printed as written.
func TestPrompts_HaveNoLiteralEscapedNewline(t *testing.T) {
	for _, project := range []promptProject{
		{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"},
		{ID: "mer", Repo: "https://github.com/o/r", AutoReview: true, WorkerLimitUnlimited: true},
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
