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
		"questions, exploration and design open no issue",
		"an issue the person provides is the parent",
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
		"start it only after",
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
