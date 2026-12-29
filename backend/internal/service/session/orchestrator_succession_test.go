package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// succession is one orchestrator holding every kind of work, over the real
// store.
type succession struct {
	store  *sqlite.Store
	fc     *fakeCommander
	svc    *Service
	old    domain.SessionRecord
	worker domain.SessionRecord
	plan   domain.WorkflowPlanID
	create func(domain.SessionKind, domain.SessionID, string) domain.SessionRecord
}

func newSuccession(t *testing.T) *succession {
	t.Helper()
	ctx := context.Background()
	s := &succession{store: sqlitetest.MustOpen(t)}
	now := time.Now().UTC()
	if err := s.store.UpsertProject(ctx, domain.ProjectRecord{ID: "mer", Path: t.TempDir(), RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	s.create = func(kind domain.SessionKind, orchestrator domain.SessionID, name string) domain.SessionRecord {
		t.Helper()
		now = now.Add(time.Second)
		rec, err := s.store.CreateSession(ctx, domain.SessionRecord{
			ProjectID: "mer", Kind: kind, OrchestratorSessionID: orchestrator, DisplayName: name, DisplayNameExplicit: name != "",
			Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now}, CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	s.old = s.create(domain.KindOrchestrator, "", "Billing")
	s.worker = s.create(domain.KindWorker, s.old.ID, "")
	plan, err := s.store.UpsertWorkflowPlan(ctx, domain.WorkflowPlanInput{
		ProjectID: "mer", OrchestratorSessionID: s.old.ID, IssueNumber: 1, Status: domain.WorkflowPlanRunning,
		IssueURL: "https://github.com/o/r/issues/1", IssueTitle: "t", IssueBranch: "feat/1", DefaultBranch: "main",
		Nodes: []domain.WorkflowNodeInput{{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 2, SubIssueTitle: "a", Branch: "feat/2"}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	s.plan = plan.ID
	if _, err := s.store.EnqueueSpawn(ctx, domain.QueuedSpawn{
		ProjectID: "mer", IssueNumber: 3, Reason: domain.QueueReasonCapacity, CreatedAt: now,
		Request: domain.QueuedSpawnRequest{ParentSessionID: s.old.ID},
	}); err != nil {
		t.Fatal(err)
	}
	s.fc = &fakeCommander{spawnFunc: func(cfg ports.SpawnConfig) domain.SessionRecord {
		return s.create(cfg.Kind, "", cfg.DisplayName)
	}}
	s.fc.retireFunc = func(_ context.Context, id domain.SessionID) error {
		s.terminate(t, id)
		return nil
	}
	s.svc = &Service{manager: s.fc, store: s.store, clock: time.Now}
	return s
}

func (s *succession) terminate(t *testing.T, id domain.SessionID) {
	t.Helper()
	rec, _, err := s.store.GetSession(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	rec.IsTerminated = true
	if err := s.store.UpdateSession(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
}

func (s *succession) assertOwner(t *testing.T, want domain.SessionID) {
	t.Helper()
	ctx := context.Background()
	worker, _, err := s.store.GetSession(ctx, s.worker.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.store.GetWorkflowPlan(ctx, s.plan)
	if err != nil {
		t.Fatal(err)
	}
	queued, err := s.store.ListQueuedSpawns(ctx, "mer")
	if err != nil || len(queued) != 1 {
		t.Fatalf("queue = %v err=%v", queued, err)
	}
	if worker.OrchestratorSessionID != want || plan.OrchestratorSessionID != want || queued[0].Request.ParentSessionID != want {
		t.Fatalf("worker=%s plan=%s queued=%s, want %s", worker.OrchestratorSessionID, plan.OrchestratorSessionID, queued[0].Request.ParentSessionID, want)
	}
}

func TestSpawnOrchestratorContinuesADeadOne(t *testing.T) {
	for name, spawn := range map[string]func(*succession) (domain.Session, error){
		"ensure": func(s *succession) (domain.Session, error) {
			return s.svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer"})
		},
		"clean": func(s *succession) (domain.Session, error) {
			return s.svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer", Clean: true})
		},
		"clean naming it": func(s *succession) (domain.Session, error) {
			return s.svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: s.old.ID})
		},
		"generic spawn": func(s *succession) (domain.Session, error) {
			sess, _, _, err := s.svc.Spawn(context.Background(), ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindOrchestrator})
			return sess, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSuccession(t)
			s.terminate(t, s.old.ID)

			got, err := spawn(s)
			if err != nil {
				t.Fatal(err)
			}
			if s.fc.spawnedCfg.ReplacesSessionID != s.old.ID || got.DisplayName != "Billing" {
				t.Fatalf("replaces=%q name=%q, want %s continued", s.fc.spawnedCfg.ReplacesSessionID, got.DisplayName, s.old.ID)
			}
			s.assertOwner(t, got.ID)
		})
	}
}

func TestSpawnOrchestratorNewNeverInherits(t *testing.T) {
	s := newSuccession(t)
	s.terminate(t, s.old.ID)

	if _, err := s.svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer", New: true}); err != nil {
		t.Fatal(err)
	}
	if s.fc.spawnedCfg.ReplacesSessionID != "" || s.fc.spawnedCfg.DisplayName != "" {
		t.Fatalf("new inherited: %+v", s.fc.spawnedCfg)
	}
	s.assertOwner(t, s.old.ID)
}

func TestFailedOrchestratorReplacementIsRecoveredByRetrying(t *testing.T) {
	for name, retry := range map[string]func(*succession) SpawnOrchestratorInput{
		"ensure": func(*succession) SpawnOrchestratorInput { return SpawnOrchestratorInput{ProjectID: "mer"} },
		"same request": func(s *succession) SpawnOrchestratorInput {
			return SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: s.old.ID}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSuccession(t)
			ctx := context.Background()
			s.fc.spawnErr = errors.New("setup failed")
			replace := SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: s.old.ID}
			if _, err := s.svc.SpawnOrchestrator(ctx, replace); err == nil {
				t.Fatal("want the spawn failure")
			}
			s.assertOwner(t, s.old.ID)
			// A failed successor may stay behind as a newer, empty, dead row.
			failed := s.create(domain.KindOrchestrator, "", "Billing")
			s.terminate(t, failed.ID)

			s.fc.spawnErr = nil
			got, err := s.svc.SpawnOrchestrator(ctx, retry(s))
			if err != nil {
				t.Fatal(err)
			}
			if s.fc.spawnedCfg.ReplacesSessionID != s.old.ID {
				t.Fatalf("replaces = %q, want %s", s.fc.spawnedCfg.ReplacesSessionID, s.old.ID)
			}
			s.assertOwner(t, got.ID)
		})
	}
}
