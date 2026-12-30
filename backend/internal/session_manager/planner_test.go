package sessionmanager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	browsersvc "github.com/aoagents/agent-orchestrator/backend/internal/service/browser"
)

// A planning chat starts read-only in the project's own folder, and neither
// ending nor cleaning it up touches that folder.
func TestPlanningChatLeavesTheProjectFolderAlone(t *testing.T) {
	launcher := &recordingLauncher{}
	m, st, rt := newChatManager(launcher)
	m.browserCapabilities = browsersvc.NewAuthority()
	m.dataDir = t.TempDir()
	deferred := deferredBackground(m)
	ws := m.workspace.(*fakeWorkspace)
	folder := t.TempDir()
	kept := filepath.Join(folder, "mine.txt")
	if err := os.WriteFile(kept, []byte("uncommitted"), 0o600); err != nil {
		t.Fatal(err)
	}
	project := st.projects["mer"]
	project.Path = folder
	st.projects["mer"] = project
	ctx := context.Background()

	rec, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindPlanner, Prompt: "plan it"})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	for _, work := range *deferred {
		work()
	}
	got := st.sessions[rec.ID]
	if got.Mode != domain.SessionModeChat || got.Metadata.WorkspacePath != folder || got.Metadata.Branch != "" {
		t.Fatalf("session = mode %q path %q branch %q", got.Mode, got.Metadata.WorkspacePath, got.Metadata.Branch)
	}
	if ws.lastCfg.SessionID != "" || rt.created != 0 {
		t.Fatal("a planning chat must not create a worktree or a terminal")
	}
	if len(launcher.started) != 1 || launcher.started[0].WorkspacePath != folder {
		t.Fatalf("chat starts = %+v", launcher.started)
	}

	// A daemon restart must not take a branchless session for a failed spawn.
	if err := m.ReconcileBackground(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if after, ok := st.sessions[rec.ID]; !ok || after.IsTerminated {
		t.Fatalf("after restart: found %v, terminated %v", ok, after.IsTerminated)
	}
	if _, err := m.Kill(ctx, rec.ID); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if _, err := m.Cleanup(ctx, "mer"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if ws.destroyed != 0 {
		t.Fatalf("destroyed %d workspaces", ws.destroyed)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("the person's file: %v", err)
	}
}

func TestPlanningChatStartsOnlyWhatCanRunReadOnly(t *testing.T) {
	m, st, _ := newChatManager(&recordingLauncher{})
	ctx := context.Background()
	_, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindPlanner, Prompt: "x", Harness: domain.HarnessAider})
	if !errors.Is(err, ErrPlannerUnsupported) {
		t.Fatalf("aider planning chat = %v", err)
	}
	st.sessions["mer-9"] = domain.SessionRecord{ID: "mer-9", ProjectID: "mer", Kind: domain.KindPlanner}
	_, _, _, err = m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, Prompt: "x", ParentSessionID: "mer-9"})
	if !errors.Is(err, ErrPlannerUnsupported) {
		t.Fatalf("worker spawned by a planning chat = %v", err)
	}
}
