package integration

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode"
	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/gitworktree"
	workspacerouter "github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/router"
	"github.com/aoagents/agent-orchestrator/backend/internal/artifactversions"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// historyAgents runs the stub agent, with Claude Code's real history removal.
type historyAgents struct{}

func (historyAgents) Agent(harness domain.AgentHarness) (ports.Agent, bool) {
	agent, ok := stubAgents{}.Agent(harness)
	return struct {
		ports.Agent
		ports.AgentHistoryRemover
	}{agent, claudecode.New()}, ok
}

// Deleting an orchestrator against real git and SQLite leaves nothing of it or
// of its worker in the data folder, and nothing comes back after a restart.
func TestDeletingAnOrchestratorLeavesNothingBehind(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	ctx := context.Background()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	repo := seedOriginClone(t, git, tmp)
	data := filepath.Join(tmp, "data")
	if err := os.MkdirAll(data, 0o750); err != nil {
		t.Fatal(err)
	}
	// Every file and folder in the data folder, but the database's own.
	snapshot := func() []string {
		var out []string
		if err := filepath.WalkDir(data, func(path string, _ fs.DirEntry, err error) error {
			if err == nil && !strings.Contains(path, ".db") {
				out = append(out, strings.TrimPrefix(path, data))
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}

	workspace, err := gitworktree.New(gitworktree.Options{
		Binary: git, ManagedRoot: filepath.Join(data, "worktrees"),
		RepoResolver: gitworktree.StaticRepoResolver{"mer": repo},
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlitetest.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.UpsertProject(ctx, domain.ProjectRecord{
		ID: "mer", Path: repo, RegisteredAt: time.Now(),
		Config: domain.ProjectConfig{
			Worker:       domain.RoleOverride{Harness: domain.HarnessClaudeCode},
			Orchestrator: domain.RoleOverride{Harness: domain.HarnessClaudeCode},
		},
	}); err != nil {
		t.Fatal(err)
	}
	messenger := &captureMessenger{}
	lcm := lifecycle.New(store, messenger)
	manager := sessionmanager.New(sessionmanager.Deps{
		Runtime: &stubRuntime{}, Agents: historyAgents{}, Workspace: workspacerouter.New(workspacerouter.Deps{Git: workspace, Projects: store}), Store: store,
		Messenger: messenger, Lifecycle: lcm, DataDir: data,
		LookPath: func(string) (string, error) { return "/usr/bin/true", nil },
	})
	lcm.SetCompletionTerminator(manager)
	branches := &prsvc.BranchDiscard{Store: store, Git: workspace, Logger: slog.New(slog.DiscardHandler),
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		SessionBranches: func(project domain.ProjectRecord, rec domain.SessionRecord) []string {
			return sessionmanager.GeneratedBranches(project, rec, data)
		}}
	svc := sessionsvc.NewWithDeps(sessionsvc.Deps{Manager: manager, Store: store, DataDir: data, Branches: branches,
		ArtifactDeleter: artifactversions.New(store, data, slog.New(slog.NewTextHandler(io.Discard, nil)))})
	before := snapshot()

	orchestrator, _, _, err := manager.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindOrchestrator})
	if err != nil {
		t.Fatalf("spawn orchestrator: %v", err)
	}
	worker, _, _, err := manager.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, Prompt: "do it", ParentSessionID: orchestrator.ID})
	if err != nil {
		t.Fatalf("spawn worker: %v", err)
	}
	var histories []string
	for _, id := range []domain.SessionID{orchestrator.ID, worker.ID} {
		rec, _, err := store.GetSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		worktree := rec.Metadata.WorkspacePath
		folder := filepath.Join(home, ".claude", "projects", regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(worktree, "-"))
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "talk.jsonl"), []byte(`{"cwd":"`+worktree+`"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		histories = append(histories, folder)
		if err := os.WriteFile(filepath.Join(worktree, "draft.txt"), []byte("not committed"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rec, _, err := store.GetSession(ctx, worker.ID)
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, git, rec.Metadata.WorkspacePath, "commit", "-q", "--allow-empty", "-m", "not integrated")

	runGit(t, git, rec.Metadata.WorkspacePath, "push", "-q", "origin", "HEAD")
	var created []string
	for _, id := range []domain.SessionID{orchestrator.ID, worker.ID} {
		rec, _, err := store.GetSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, rec.Metadata.Branch)
	}

	check, err := svc.CheckOrchestratorDeletion(ctx, orchestrator.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	var acknowledged []string
	for _, item := range check.Pending {
		acknowledged = append(acknowledged, item.Key)
	}
	if check.Workers != 1 || !slices.ContainsFunc(check.Pending, func(item sessionsvc.DeletionItem) bool { return item.Cause == sessionsvc.PendingUnmerged }) {
		t.Fatalf("check = %+v, want one worker with a commit missing from main", check)
	}
	var kept []domain.KeptBranch
	if err := svc.DeleteOrchestrator(ctx, orchestrator.ID, sessionsvc.DeleteOrchestratorOptions{
		Acknowledged: acknowledged,
		BranchesKept: func(got []domain.KeptBranch) { kept = got },
	}); err != nil {
		t.Fatal(err)
	}
	for _, branch := range created {
		if out, err := exec.Command(git, "-C", repo, "for-each-ref", "refs/heads/"+branch).Output(); err != nil || len(out) != 0 {
			t.Fatalf("branch %s remains: %s (%v)", branch, out, err)
		}
	}
	// With no provider connected, the pushed copy stays and is named.
	want := []domain.KeptBranch{{Branch: created[1], Remote: true, Reason: domain.KeptNoProvider}}
	if !slices.Equal(kept, want) {
		t.Fatalf("kept = %+v, want %+v", kept, want)
	}

	left := slices.DeleteFunc(snapshot(), func(path string) bool {
		return slices.Contains(before, path)
	})
	// Folders shared by every session of a project stay, empty.
	left = slices.DeleteFunc(left, func(path string) bool {
		info, err := os.Stat(data + path)
		if err != nil || !info.IsDir() {
			return false
		}
		return !strings.Contains(path, string(orchestrator.ID)) && !strings.Contains(path, string(worker.ID)) && emptyOfFiles(data+path)
	})
	if len(left) != 0 {
		t.Fatalf("left in the data folder: %v", left)
	}
	for _, folder := range histories {
		if _, err := os.Stat(folder); !os.IsNotExist(err) {
			t.Fatalf("history %s remains (%v)", folder, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sqlite.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	sessions, err := reopened.ListSessions(ctx, "mer")
	if err != nil || len(sessions) != 0 {
		t.Fatalf("after restart: %v, %v", sessions, err)
	}
}

func emptyOfFiles(dir string) bool {
	empty := true
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			empty = false
		}
		return nil
	})
	return empty
}
