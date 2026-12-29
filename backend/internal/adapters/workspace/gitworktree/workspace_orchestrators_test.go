package gitworktree

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// sessionOrchestratorConfig is the config of one orchestrator session, with the
// per-session branch the session manager generates for it.
func sessionOrchestratorConfig(id domain.SessionID) ports.WorkspaceConfig {
	cfg := orchestratorTestConfig()
	cfg.SessionID = id
	cfg.Branch = "orchestrator/" + domain.OrchestratorWorktreeName(cfg.SessionPrefix, id)
	return cfg
}

func TestWorkspaceIntegrationOrchestratorsOfOneProjectDoNotShareWorktrees(t *testing.T) {
	ws, git, repo, _ := newOrphanTestWorkspace(t)
	ctx := context.Background()

	first, err := ws.Create(ctx, sessionOrchestratorConfig("todo-app-1"))
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	if err := os.WriteFile(filepath.Join(first.Path, "uncommitted.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := ws.Create(ctx, sessionOrchestratorConfig("todo-app-2"))
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if first.Path == second.Path || first.Branch == second.Branch {
		t.Fatalf("orchestrators share a worktree or branch: first %#v, second %#v", first, second)
	}

	// Repairing an orphaned folder of one orchestrator leaves the other alone.
	orphanWorktree(t, git, repo, second.Path)
	if _, err := ws.Create(ctx, sessionOrchestratorConfig("todo-app-2")); err != nil {
		t.Fatalf("recreate second: %v", err)
	}
	if _, err := os.Stat(filepath.Join(first.Path, "uncommitted.txt")); err != nil {
		t.Fatalf("first orchestrator's worktree was touched: %v", err)
	}
	if got := orphanedSiblings(t, first.Path); len(got) != 0 {
		t.Fatalf("first orchestrator's folder was moved aside: %v", got)
	}
}

func TestWorkspaceIntegrationRestoreKeepsLegacyOrchestratorPathAndBranch(t *testing.T) {
	ws, git, repo, _ := newOrphanTestWorkspace(t)
	ctx := context.Background()

	// A worktree as created when the folder and branch were shared per project.
	path := filepath.Join(ws.managedRoot, "todo-app", "orchestrator", "todo-app-orchestrator")
	const branch = "ao/todo-app-orchestrator"
	runGit(t, git, repo, "worktree", "add", "-b", branch, path, "main")

	cfg := orchestratorTestConfig()
	cfg.SessionID = "todo-app-1"
	cfg.Branch = branch
	cfg.Path = path
	for _, step := range []string{"registered", "removed"} {
		if step == "removed" {
			runGit(t, git, repo, "worktree", "remove", path)
		}
		info, err := ws.Restore(ctx, cfg)
		if err != nil {
			t.Fatalf("%s: restore: %v", step, err)
		}
		if info.Path != path || info.Branch != branch {
			t.Fatalf("%s: restore = %q on %q, want %q on %q", step, info.Path, info.Branch, path, branch)
		}
	}
}
