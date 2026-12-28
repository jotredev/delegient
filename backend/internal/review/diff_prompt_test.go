package review

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode"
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
	for _, unwanted := range []string{"Read tool", "NOT REVIEWED", "could NOT"} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("prompt has %q:\n%s", unwanted, prompt)
		}
	}
}

// The validator only reads a bracketed path as `git show '<commit>:<path>' --`,
// so the normal instructions, not just the failed-diff task, must say so.
func TestReviewPromptShowsTheReadCommandTheValidatorAccepts(t *testing.T) {
	const form = "git show '<commit>:<path>' --"
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1", PRURL: "u", TargetSHA: "aaa",
		Diffs: []reviewDiff{{RunID: "run-1", PRURL: "u", Head: "aaa", MergeBase: "m", Path: "/d.patch", Lines: 4}},
	})
	if !strings.Contains(prompt, "`"+form+"`") {
		t.Fatalf("prompt lacks %q:\n%s", form, prompt)
	}
	command := strings.NewReplacer("<commit>", "aaa", "<path>", "app/[id]/page.tsx").Replace(form)
	if !claudecode.ReviewerShellCommandAllowed(command, "w-1") {
		t.Errorf("validator rejects %q", command)
	}
}

func TestReviewPromptStatesAMissingDiff(t *testing.T) {
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1", PRURL: "u", TargetSHA: "aaa",
		Diffs: []reviewDiff{{RunID: "run-1", PRURL: "u", Head: "aaa", Err: "the base commit is not in this repository"}},
	})
	for _, want := range []string{
		"run run-1 (u): Delegient could NOT generate the diff (the base commit is not in this repository)",
		"Never request the diff of the whole range",
		"git diff --name-status --no-renames <base-sha>...aaa",
		"any added file may be its rename",
		"do not approve",
		"one file at a time",
		"Say in your summary",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, diffEndMarker) {
		t.Errorf("prompt asks to read a diff file that does not exist:\n%s", prompt)
	}
}

func TestReviewPromptForbidsApprovingAnUnreviewedFile(t *testing.T) {
	const renamed = `".env" -> "settings.txt"`
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1", PRURL: "u", TargetSHA: "aaa",
		Diffs: []reviewDiff{{RunID: "run-1", PRURL: "u", Head: "aaa", MergeBase: "m", Path: "/d.patch", Lines: 4, Unreviewed: []string{renamed}}},
	})
	for _, want := range []string{"NOT REVIEWED: " + renamed, "You cannot approve", "changes_requested", "a person"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}

func TestReviewPromptBlocksApprovalWhenAFailedDiffHasAnUnreviewedFile(t *testing.T) {
	const renamed = `".env" -> "settings.txt"`
	prompt, _ := reviewTexts(LaunchSpec{
		Harness: domain.ReviewerClaudeCode, WorkerID: "w-1", RunID: "run-1", PRURL: "u", TargetSHA: "aaa",
		Diffs: []reviewDiff{{RunID: "run-1", PRURL: "u", Head: "aaa", Err: "could not write the diff file", Classified: true, Unreviewed: []string{renamed}}},
	})
	for _, want := range []string{"could NOT generate", "NOT REVIEWED: " + renamed, "You cannot approve", "changes_requested", "git diff --name-status <base-sha>...aaa"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "may be its rename") || strings.Contains(prompt, diffEndMarker) {
		t.Errorf("prompt has text for another case:\n%s", prompt)
	}
}

// A path given to git diff also selects everything under it, so a file replaced
// by a folder would print the .env* file now inside it.
func TestReviewPromptWithoutDiffReadsOnlyExactBlobs(t *testing.T) {
	for name, tt := range map[string]struct {
		diff reviewDiff
		want []string
	}{
		"files were listed": {
			diff: reviewDiff{MergeBase: "mmm", Classified: true, Omitted: []string{"config/.env"}},
			want: []string{"git show 'mmm:<path>' --", "added or modified", "git show 'aaa:<path>' --", "Withheld paths, never read either side of them: \"config/.env\""},
		},
		"nothing was listed": {
			want: []string{"git show '<merge-base>:<path>' --", "git show 'aaa:<path>' --", "the common ancestor of the pull request's base and the queued commit, not the tip of the base", "do not read the old side and do not approve"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tt.diff.RunID, tt.diff.PRURL, tt.diff.Head, tt.diff.Err = "run-1", "u", "aaa", "git diff failed"
			text := reviewDiffText([]reviewDiff{tt.diff})
			for _, want := range append(tt.want, "Never use `git diff` with a path", "If you cannot verify every other changed file, do not approve") {
				if !strings.Contains(text, want) {
					t.Errorf("task lacks %q:\n%s", want, text)
				}
			}
			if strings.Contains(text, "-- <path>") {
				t.Errorf("task suggests reading by pathspec:\n%s", text)
			}
		})
	}
}
