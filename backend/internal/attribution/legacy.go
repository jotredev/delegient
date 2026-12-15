// Package attribution undoes the retired commit-attribution hook setup.
//
// Earlier versions pointed each session worktree's worktree-scoped
// core.hooksPath at a dispatcher directory under the data dir. These helpers
// find worktrees still configured that way and put their git config back.
package attribution

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	aoprocess "github.com/aoagents/agent-orchestrator/backend/internal/process"
)

const (
	// configCoAuthor is the worktree-scoped key the retired hook read its
	// trailer value from.
	configCoAuthor = "orchestrator.coauthor"
	// configOriginalHooksPath recorded a core.hooksPath that the worktree's own
	// config set before the retired setup replaced it, so RemoveFromWorktree
	// can put it back.
	configOriginalHooksPath = "orchestrator.originalHooksPath"
)

// HooksDir is the directory under the daemon data dir that held one hooks
// directory per repository.
func HooksDir(dataDir string) string { return filepath.Join(dataDir, "git-hooks") }

// worktreeGit runs git in worktree and returns its trimmed combined output.
func worktreeGit(ctx context.Context, worktree string) func(...string) (string, error) {
	return func(args ...string) (string, error) {
		cmd := aoprocess.CommandContext(ctx, "git", append([]string{"-C", worktree}, args...)...)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
}

// within reports whether path is base or below it.
func within(base, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// RemoveFromWorktree undoes the retired worktree setup, restoring a
// worktree-scoped hooksPath it saved. The repository's own config is never touched.
func RemoveFromWorktree(ctx context.Context, worktree string) error {
	git := func(args ...string) (string, error) {
		cmd := aoprocess.CommandContext(ctx, "git", append([]string{"-C", worktree, "config", "--worktree"}, args...)...)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	// Restore the saved hooksPath before its record goes, so a failure part
	// way through never loses the person's own setting.
	original, _ := git("--get", configOriginalHooksPath)
	if original != "" {
		if out, err := git("--replace-all", "core.hooksPath", original); err != nil {
			return fmt.Errorf("attribution: restore hooksPath: %s: %w", out, err)
		}
	} else if out, err := git("--unset-all", "core.hooksPath"); err != nil && !isMissingKey(err) {
		return fmt.Errorf("attribution: unset core.hooksPath: %s: %w", out, err)
	}
	for _, key := range []string{configCoAuthor, configOriginalHooksPath} {
		if out, err := git("--unset-all", key); err != nil && !isMissingKey(err) {
			return fmt.Errorf("attribution: unset %s: %s: %w", key, out, err)
		}
	}
	return nil
}

// ConfiguredFor reports whether the worktree's hooks point into base
// (HooksDir), that is, whether the retired setup ran there. A worktree with no
// worktree-scoped hooksPath is not configured; any other git failure is
// returned, since the worktree could not be checked.
func ConfiguredFor(ctx context.Context, worktree, base string) (bool, error) {
	current, err := worktreeGit(ctx, worktree)("config", "--worktree", "--get", "core.hooksPath")
	if err != nil {
		// `git config --get` exits 1 for a key that is not set (5 is for
		// --unset); git failing to run at all exits with something else.
		var exitErr interface{ ExitCode() int }
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && current == "" {
			return false, nil
		}
		return false, fmt.Errorf("attribution: read core.hooksPath: %s: %w", current, err)
	}
	return current != "" && within(base, current), nil
}

// isMissingKey reports git config's exit status 5: the key was not set.
func isMissingKey(err error) bool {
	var exitErr interface{ ExitCode() int }
	return errors.As(err, &exitErr) && exitErr.ExitCode() == 5
}
