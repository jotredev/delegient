package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/sessionartifacts"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// orchestratorCommander kills and deletes through the store, as the manager
// does, and can fail any one step.
type orchestratorCommander struct {
	*storeDeletingCommander
	dirtyErr  error
	killErr   error
	deleteErr error
	// dirtyAfterStop: the agent wrote while it was being stopped.
	dirtyAfterStop bool
	killed         []domain.SessionID
}

func (c *orchestratorCommander) CheckWorkspaceClean(context.Context, domain.SessionID) error {
	return c.dirtyErr
}

func (c *orchestratorCommander) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	if c.killErr != nil {
		return false, c.killErr
	}
	c.killed = append(c.killed, id)
	if c.dirtyAfterStop {
		c.dirtyErr = ports.ErrWorkspaceDirty
	}
	rec, _, err := c.store.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	rec.IsTerminated = true
	return true, c.store.UpdateSession(ctx, rec)
}

func (c *orchestratorCommander) DeleteSession(ctx context.Context, id domain.SessionID, cleanup bool) error {
	if c.deleteErr != nil {
		return c.deleteErr
	}
	return c.storeDeletingCommander.DeleteSession(ctx, id, cleanup)
}

func newOrchestratorFixture(t *testing.T) (keptFixture, *orchestratorCommander) {
	t.Helper()
	f := newKeptFixture(t)
	commander := &orchestratorCommander{storeDeletingCommander: &storeDeletingCommander{fakeCommander: &fakeCommander{}, store: f.store}}
	f.svc = NewWithDeps(Deps{Manager: commander, Store: f.store, DataDir: f.dataDir, ArtifactDeleter: dirEmptier{dataDir: f.dataDir}})
	return f, commander
}

func (f keptFixture) session(t *testing.T, rec domain.SessionRecord) domain.SessionID {
	t.Helper()
	rec.ProjectID, rec.Harness, rec.CreatedAt, rec.UpdatedAt = "mer", domain.HarnessClaudeCode, f.now, f.now
	terminated := rec.IsTerminated
	rec.IsTerminated = false
	created, err := f.store.CreateSession(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	if terminated {
		created.IsTerminated = true
		if err := f.store.UpdateSession(context.Background(), created); err != nil {
			t.Fatal(err)
		}
	}
	return created.ID
}

func TestDeleteOrchestrator(t *testing.T) {
	for name, tc := range map[string]struct {
		state      domain.ActivityState
		terminated bool
		wantKill   bool
	}{
		"working":  {state: domain.ActivityActive, wantKill: true},
		"stopped":  {state: domain.ActivityExited, wantKill: true},
		"archived": {state: domain.ActivityExited, terminated: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, commander := newOrchestratorFixture(t)
			id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, IsTerminated: tc.terminated,
				Activity: domain.Activity{State: tc.state, LastActivityAt: f.now}})
			workerID := f.session(t, domain.SessionRecord{Kind: domain.KindWorker, OrchestratorSessionID: id,
				Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: f.now}})

			if err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true}); err != nil {
				t.Fatalf("DeleteOrchestrator: %v", err)
			}
			if killed := len(commander.killed) == 1; killed != tc.wantKill {
				t.Fatalf("killed = %v, want kill %v", commander.killed, tc.wantKill)
			}
			// A restarted daemon reads the same database.
			if err := f.store.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := sqlite.Open(f.dataDir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = reopened.Close() })
			if _, found, err := reopened.GetSession(ctx, id); err != nil || found {
				t.Fatalf("orchestrator after restart: found=%v err=%v", found, err)
			}
			worker, found, err := reopened.GetSession(ctx, workerID)
			if err != nil || !found || worker.IsTerminated || worker.Activity.State != domain.ActivityActive || worker.OrchestratorSessionID != "" {
				t.Fatalf("worker after delete = %+v, found=%v err=%v; want still working, unlinked", worker, found, err)
			}
		})
	}
}

func TestDeleteOrchestratorWithUncommittedChangesTouchesNothing(t *testing.T) {
	ctx := context.Background()
	f, commander := newOrchestratorFixture(t)
	commander.dirtyErr = ports.ErrWorkspaceDirty
	id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: f.now}})

	err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true})
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "ORCHESTRATOR_WORKSPACE_DIRTY" {
		t.Fatalf("err = %v, want ORCHESTRATOR_WORKSPACE_DIRTY", err)
	}
	rec, found, _ := f.store.GetSession(ctx, id)
	if len(commander.killed) != 0 || !found || rec.IsTerminated {
		t.Fatalf("killed=%v found=%v terminated=%v; want the orchestrator untouched", commander.killed, found, rec.IsTerminated)
	}
}

func TestDeleteOrchestratorCanBeRetriedAfterAnyStepFails(t *testing.T) {
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		fail           func(*orchestratorCommander, error)
		wantTerminated bool
	}{
		"check":  {fail: func(c *orchestratorCommander, err error) { c.dirtyErr = err }},
		"stop":   {fail: func(c *orchestratorCommander, err error) { c.killErr = err }},
		"delete": {fail: func(c *orchestratorCommander, err error) { c.deleteErr = err }, wantTerminated: true},
		"worktree kept": {fail: func(c *orchestratorCommander, err error) {
			c.deleteErr = nil
			if err != nil {
				c.deleteErr = &sessionmanager.CleanupRefusedError{Code: domain.CleanupSkipDirty, Reason: "workspace has uncommitted changes"}
			}
		}, wantTerminated: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, commander := newOrchestratorFixture(t)
			id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: f.now}})
			tc.fail(commander, boom)

			if err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true}); err == nil {
				t.Fatal("DeleteOrchestrator succeeded")
			}
			rec, found, _ := f.store.GetSession(ctx, id)
			if !found || rec.IsTerminated != tc.wantTerminated {
				t.Fatalf("found=%v terminated=%v, want it kept with terminated=%v", found, rec.IsTerminated, tc.wantTerminated)
			}

			tc.fail(commander, nil)
			if err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true}); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if _, found, _ := f.store.GetSession(ctx, id); found {
				t.Fatal("orchestrator survived the retry")
			}
		})
	}
}

func TestDeleteOrchestratorRechecksTheFolderOnceStopped(t *testing.T) {
	ctx := context.Background()
	f, commander := newOrchestratorFixture(t)
	commander.dirtyAfterStop = true
	id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: f.now}})
	stopped := 0

	err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true, Stopped: func() error { stopped++; return nil }})
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "ORCHESTRATOR_WORKSPACE_DIRTY" {
		t.Fatalf("err = %v, want ORCHESTRATOR_WORKSPACE_DIRTY", err)
	}
	rec, found, _ := f.store.GetSession(ctx, id)
	if !found || !rec.IsTerminated || stopped != 1 {
		t.Fatalf("found=%v terminated=%v stopped=%d; want it kept, stopped and reported", found, rec.IsTerminated, stopped)
	}
}

func TestDeleteOrchestratorReportsTheStopBeforeDeleting(t *testing.T) {
	for name, terminated := range map[string]bool{"live": false, "already archived": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, _ := newOrchestratorFixture(t)
			id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, IsTerminated: terminated, Activity: domain.Activity{State: domain.ActivityExited, LastActivityAt: f.now}})
			boom := errors.New("boom")

			err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true, Stopped: func() error { return boom }})
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v, want boom", err)
			}
			if _, found, _ := f.store.GetSession(ctx, id); !found {
				t.Fatal("deleted although the stop could not be handled")
			}
		})
	}
}

func TestDeleteOrchestratorArtifacts(t *testing.T) {
	for name, keep := range map[string]bool{"kept": true, "deleted": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, _ := newOrchestratorFixture(t)
			id := f.session(t, domain.SessionRecord{Kind: domain.KindOrchestrator, IsTerminated: true, Activity: domain.Activity{State: domain.ActivityExited, LastActivityAt: f.now}})
			file := filepath.Join(sessionartifacts.Dir(f.dataDir, id), "report.md")
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}

			if err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: keep}); err != nil {
				t.Fatalf("DeleteOrchestrator: %v", err)
			}
			_, err := os.Stat(file)
			if kept := err == nil; kept != keep {
				t.Fatalf("artifact kept = %v (%v), want %v", kept, err, keep)
			}
		})
	}
}

func TestDeleteOrchestratorRefusesAWorker(t *testing.T) {
	ctx := context.Background()
	f, commander := newOrchestratorFixture(t)
	id := f.session(t, domain.SessionRecord{Kind: domain.KindWorker, Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: f.now}})

	err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{KeepArtifacts: true})
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "SESSION_NOT_ORCHESTRATOR" {
		t.Fatalf("err = %v, want SESSION_NOT_ORCHESTRATOR", err)
	}
	if len(commander.killed) != 0 {
		t.Fatalf("killed a worker: %v", commander.killed)
	}
}
