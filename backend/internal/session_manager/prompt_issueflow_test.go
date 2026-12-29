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
		"An issue the person provides is the parent",
		"feat/<n>-<slug>",
		"fix/<n>-<slug>",
		"latest `main`",
		"as a draft",
		"Closes #<parent>",
		"--issue <sub-issue> --base <issue-branch>",
		"one sub-issue per worker",
		"tests of its own part",
		"end-to-end",
		"Depends on #<n>",
		"waits in the queue until the PR it depends on is merged",
		"delegient pr merge-sub",
		"merge commit",
		"never merge into `main`",
		"SUB_PR_NO_CHECKS",
		"tell the person",
		"delegient pr sync",
		"never rebase",
		"sync sub-issue",
		"Never add AI attribution",
		"never merges the final PR",
		"independent bug",
		"sub-issue of the issue in progress",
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
		"- One sub-issue per worker, created as a native GitHub sub-issue of the parent. Write its body with exactly these headings, in this order: `## Goal`, `## Context`, `## May touch` (one file or folder per bullet), `## Must not touch` (one per bullet, with the reason), `## Acceptance criteria` (one per bullet, each followed by ` — checked by: <how>`), `## Delivery` (one bullet per thing to hand over). Write the content in the person's language. In a sub-issue that needs another one, write `Depends on #<n>` under Context.\n" +
			"- After creating the sub-issues and before spawning the first worker, register the plan with `delegient workflow plan put --file <plan.json>`: each sub-issue with its dependencies, agent, model and effort. Register it again whenever it changes (a new sub-issue, a changed dependency), so the person can follow the work in the Workflow view.\n" +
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
		"1. Independent workers work in parallel",
		"2. Each piece is merged into the issue branch once its CI passed and it has no conflicts, with no reviewer",
		"3. With every piece merged and the branch in sync",
		"git fetch origin",
		"delegient review trigger --pr <final-pr-url>",
		"4. If it asks for changes",
		"delegient session restore <worker-session-id>",
		"Findings of different parts are fixed at the same time",
		"5. Once every correction is merged",
		"once per batch",
		"6. When the reviewer approves, mark the final PR ready",
		"\"finalPrUrl\"",
	} {
		if !strings.Contains(got, want) && !strings.Contains(got, strings.ReplaceAll(want, "\"", "`")) {
			t.Fatalf("orchestrator prompt missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"the reviewer approved the current head", "its reviewer rejects the PR without them"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("orchestrator prompt still asks for a reviewer per part: %q", unwanted)
		}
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
