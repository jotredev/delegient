package sessionmanager

import (
	"strings"
	"testing"
)

func TestOrchestratorPromptNamesTheWorkerLimitAndTheQueue(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main", WorkerLimit: 3})
	want := "- This project runs up to 3 workers at once. The limit is shared by every orchestrator of the project. A worker keeps its place until its PR is merged or its session ends; past the limit, `delegient spawn` queues the task, and Delegient starts it when a place frees and tells you."
	if !strings.Contains(got, want) {
		t.Fatalf("prompt lacks the worker limit line:\n%s", got)
	}
}

func TestOrchestratorPromptSaysWhenThereIsNoWorkerLimit(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main", WorkerLimitUnlimited: true})
	want := "- There is no limit on workers at once in this project."
	if !strings.Contains(got, want) || strings.Contains(got, "A worker keeps its place") {
		t.Fatalf("prompt lacks the unlimited line:\n%s", got)
	}
}

func TestOrchestratorPromptDefaultsTheWorkerLimitToFive(t *testing.T) {
	got := orchestratorPromptFor(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	if !strings.Contains(got, "up to 5 workers at once") {
		t.Fatalf("prompt lacks the default limit:\n%s", got)
	}
}
