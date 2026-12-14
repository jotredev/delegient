package sessionmanager

import (
	"strings"
	"testing"
)

const oldParallelLine = "- Independent sub-issues run in parallel, within the project's worker limit. A dependent one waits: start it only after the PR it depends on is merged into the issue branch, so it starts from that code."

func TestOrchestratorPromptNamesTheWorkerLimitAndTheQueue(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main", WorkerLimit: 3})
	want := "- Independent sub-issues run in parallel, up to 3 workers at once in this project. A worker keeps its place until its sub-PR is merged into the issue branch. Spawn every sub-issue once the plan is registered: past the limit, `delegient spawn` queues the task and Delegient starts it when a place frees, and tells you. A dependent sub-issue also waits in the queue until the PR it depends on is merged into the issue branch, so it starts from that code."
	if !strings.Contains(got, want) {
		t.Fatalf("prompt lacks the worker limit line:\n%s", got)
	}
	if strings.Contains(got, oldParallelLine) {
		t.Fatal("the old parallel line is still there")
	}
}

func TestOrchestratorPromptSaysWhenThereIsNoWorkerLimit(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main", WorkerLimitUnlimited: true})
	want := "- There is no limit on workers at once in this project. Spawn every sub-issue once the plan is registered. A dependent sub-issue waits in the queue until the PR it depends on is merged into the issue branch, so it starts from that code."
	if !strings.Contains(got, want) || strings.Contains(got, "workers at once in this project. A worker keeps") {
		t.Fatalf("prompt lacks the unlimited line:\n%s", got)
	}
}

func TestOrchestratorPromptDefaultsTheWorkerLimitToFive(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	if !strings.Contains(got, "up to 5 workers at once in this project") {
		t.Fatalf("prompt lacks the default limit:\n%s", got)
	}
}
