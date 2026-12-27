package review

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestReviewPromptPointsEachPullRequestAtItsDiffFile(t *testing.T) {
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1",
		ReviewQueue: []ports.ReviewTask{
			{RunID: "run-1", PRURL: "https://github.com/o/r/pull/1", TargetSHA: "aaa"},
			{RunID: "run-2", PRURL: "https://github.com/o/r/pull/2", TargetSHA: "bbb"},
		},
		Diffs: []reviewDiff{
			{RunID: "run-1", PRURL: "https://github.com/o/r/pull/1", Head: "aaa", MergeBase: "m1", Path: "/data/diff-run-1.patch", Lines: 40},
			{RunID: "run-2", PRURL: "https://github.com/o/r/pull/2", Head: "bbb", MergeBase: "m2", Path: "/data/diff-run-2.patch", Lines: 90000},
		},
	})
	for _, want := range []string{
		"run run-1 (https://github.com/o/r/pull/1): `/data/diff-run-1.patch` (40 lines, m1...aaa)",
		"run run-2 (https://github.com/o/r/pull/2): `/data/diff-run-2.patch` (90000 lines, m2...bbb)",
		"complete and authoritative source",
		"offset and limit",
		"until the line `" + diffEndMarker + "`",
		"terminal output can arrive truncated",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}

func TestReviewPromptStatesAMissingDiff(t *testing.T) {
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1", PRURL: "u", TargetSHA: "aaa",
		Diffs: []reviewDiff{{RunID: "run-1", PRURL: "u", Head: "aaa", Err: "the base commit is not in this repository"}},
	})
	for _, want := range []string{
		"run run-1 (u): Delegient could NOT generate the diff (the base commit is not in this repository)",
		"Do not treat any terminal output as the complete diff",
		"say in your summary",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}
