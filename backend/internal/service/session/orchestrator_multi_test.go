package session

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func twoOrchestrators() *fakeStore {
	st := newFakeStore()
	st.projects["mer"] = domain.ProjectRecord{ID: "mer"}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	st.sessions["mer-1"] = domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Kind: domain.KindOrchestrator, DisplayName: "Billing", DisplayNameExplicit: true, CreatedAt: base}
	st.sessions["mer-2"] = domain.SessionRecord{ID: "mer-2", ProjectID: "mer", Kind: domain.KindOrchestrator, CreatedAt: base.Add(time.Hour)}
	st.sessions["mer-3"] = domain.SessionRecord{ID: "mer-3", ProjectID: "mer", Kind: domain.KindWorker, OrchestratorSessionID: "mer-1"}
	st.sessions["mer-4"] = domain.SessionRecord{ID: "mer-4", ProjectID: "mer", Kind: domain.KindWorker, OrchestratorSessionID: "mer-2"}
	return st
}

func TestSpawnOrchestratorNewLeavesTheOthersLive(t *testing.T) {
	st := twoOrchestrators()
	fc := &fakeCommander{}
	svc := &Service{manager: fc, store: st}

	got, err := svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer", New: true, Name: "  Payments  "})
	if err != nil {
		t.Fatalf("SpawnOrchestrator: %v", err)
	}
	if got.ID != "mer-9" || fc.spawnCalls != 1 {
		t.Fatalf("got %q after %d spawns, want a new orchestrator", got.ID, fc.spawnCalls)
	}
	if fc.spawnedCfg.DisplayName != "Payments" || !fc.spawnedCfg.DisplayNameExplicit {
		t.Fatalf("name = %q explicit=%v", fc.spawnedCfg.DisplayName, fc.spawnedCfg.DisplayNameExplicit)
	}
	if fc.spawnedCfg.ReplacesSessionID != "" {
		t.Fatalf("a new orchestrator continues the chat of %q, want an empty chat", fc.spawnedCfg.ReplacesSessionID)
	}
	if len(fc.retired) != 0 || len(fc.sent) != 0 || len(fc.killed) != 0 {
		t.Fatalf("existing orchestrators touched: retired=%v sent=%v killed=%v", fc.retired, fc.sent, fc.killed)
	}
}

func TestSpawnOrchestratorEnsureReturnsNewest(t *testing.T) {
	fc := &fakeCommander{}
	svc := &Service{manager: fc, store: twoOrchestrators()}

	got, err := svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer"})
	if err != nil || got.ID != "mer-2" || fc.spawned {
		t.Fatalf("got %q spawned=%v err=%v, want the newest mer-2", got.ID, fc.spawned, err)
	}
}

func TestSpawnOrchestratorCleanReplacesOnlyOne(t *testing.T) {
	for name, tc := range map[string]struct {
		target, want domain.SessionID
		name         string
		worker       domain.SessionID
		kept         domain.SessionID
	}{
		"named":  {target: "mer-1", want: "mer-1", name: "Billing", worker: "mer-3", kept: "mer-4"},
		"newest": {want: "mer-2", worker: "mer-4", kept: "mer-3"},
	} {
		t.Run(name, func(t *testing.T) {
			st := twoOrchestrators()
			fc := &fakeCommander{}
			svc := &Service{manager: fc, store: st}

			if _, err := svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: tc.target}); err != nil {
				t.Fatalf("SpawnOrchestrator: %v", err)
			}
			if !slices.Equal(fc.retired, []domain.SessionID{tc.want}) || !slices.Equal(fc.sent, []domain.SessionID{tc.want}) {
				t.Fatalf("retired=%v notified=%v, want only %s", fc.retired, fc.sent, tc.want)
			}
			if fc.spawnedCfg.DisplayName != tc.name || fc.spawnedCfg.DisplayNameExplicit != (tc.name != "") {
				t.Fatalf("successor name = %q, want %q", fc.spawnedCfg.DisplayName, tc.name)
			}
			if fc.spawnedCfg.ReplacesSessionID != tc.want {
				t.Fatalf("successor continues the chat of %q, want %s", fc.spawnedCfg.ReplacesSessionID, tc.want)
			}
			if got := st.sessions[tc.worker].OrchestratorSessionID; got != "mer-9" {
				t.Fatalf("%s belongs to %q, want the successor", tc.worker, got)
			}
			if got := st.sessions[tc.kept].OrchestratorSessionID; got == "mer-9" {
				t.Fatalf("%s of the other orchestrator was moved", tc.kept)
			}
		})
	}
}

func TestSpawnOrchestratorRejectsInvalidRequests(t *testing.T) {
	for name, tc := range map[string]struct {
		in   SpawnOrchestratorInput
		code string
	}{
		"worker target":     {SpawnOrchestratorInput{Clean: true, ReplaceSessionID: "mer-3"}, "ORCHESTRATOR_REPLACE_TARGET_INVALID"},
		"unknown target":    {SpawnOrchestratorInput{Clean: true, ReplaceSessionID: "nope"}, "ORCHESTRATOR_REPLACE_TARGET_INVALID"},
		"terminated target": {SpawnOrchestratorInput{Clean: true, ReplaceSessionID: "mer-5"}, "ORCHESTRATOR_REPLACE_TARGET_INVALID"},
		"other project":     {SpawnOrchestratorInput{Clean: true, ReplaceSessionID: "oth-1"}, "ORCHESTRATOR_REPLACE_TARGET_INVALID"},
		"new and clean":     {SpawnOrchestratorInput{New: true, Clean: true}, "ORCHESTRATOR_OPTIONS_CONFLICT"},
		"replace no clean":  {SpawnOrchestratorInput{ReplaceSessionID: "mer-1"}, "ORCHESTRATOR_OPTIONS_CONFLICT"},
		"name no new":       {SpawnOrchestratorInput{Name: "x"}, "ORCHESTRATOR_OPTIONS_CONFLICT"},
		"long name":         {SpawnOrchestratorInput{New: true, Name: strings.Repeat("é", maxDisplayNameLen+1)}, "DISPLAY_NAME_TOO_LONG"},
	} {
		t.Run(name, func(t *testing.T) {
			st := twoOrchestrators()
			st.sessions["mer-5"] = domain.SessionRecord{ID: "mer-5", ProjectID: "mer", Kind: domain.KindOrchestrator, IsTerminated: true}
			st.sessions["oth-1"] = domain.SessionRecord{ID: "oth-1", ProjectID: "oth", Kind: domain.KindOrchestrator}
			fc := &fakeCommander{}
			svc := &Service{manager: fc, store: st}
			tc.in.ProjectID = "mer"

			_, err := svc.SpawnOrchestrator(context.Background(), tc.in)
			var apiErr *apierr.Error
			if !errors.As(err, &apiErr) || apiErr.Code != tc.code {
				t.Fatalf("err = %v, want %s", err, tc.code)
			}
			if fc.spawned || len(fc.retired) != 0 {
				t.Fatalf("spawned=%v retired=%v on a rejected request", fc.spawned, fc.retired)
			}
		})
	}
}

// The successor takes over the linked sessions and the non-abandoned plans in
// the real store; an abandoned plan stays with the retired orchestrator.
func TestSpawnOrchestratorReplacementHandsOverStoredWork(t *testing.T) {
	ctx := context.Background()
	store := sqlitetest.MustOpen(t)
	now := time.Now().UTC()
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "mer", Path: t.TempDir(), RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	create := func(kind domain.SessionKind, orchestrator domain.SessionID, name string) domain.SessionRecord {
		t.Helper()
		rec, err := store.CreateSession(ctx, domain.SessionRecord{
			ProjectID: "mer", Kind: kind, OrchestratorSessionID: orchestrator, DisplayName: name, DisplayNameExplicit: name != "",
			Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now}, CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	old := create(domain.KindOrchestrator, "", "Billing")
	worker := create(domain.KindWorker, old.ID, "")
	plan := func(issue int, status domain.WorkflowPlanStatus) domain.WorkflowPlanID {
		t.Helper()
		p, err := store.UpsertWorkflowPlan(ctx, domain.WorkflowPlanInput{
			ProjectID: "mer", OrchestratorSessionID: old.ID, IssueNumber: issue, Status: status,
			IssueURL: "https://github.com/o/r/issues/1", IssueTitle: "t", IssueBranch: "feat/1", DefaultBranch: "main",
			Nodes: []domain.WorkflowNodeInput{{Kind: domain.WorkflowNodeWorker, SubIssueNumber: issue + 100, SubIssueTitle: "a", Branch: "feat/2"}},
		}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	running := plan(1, domain.WorkflowPlanRunning)
	abandoned := plan(2, domain.WorkflowPlanAbandoned)

	fc := &fakeCommander{spawnFunc: func(cfg ports.SpawnConfig) domain.SessionRecord {
		return create(cfg.Kind, "", cfg.DisplayName)
	}}
	fc.retireFunc = func(context.Context, domain.SessionID) error { return nil }
	svc := &Service{manager: fc, store: store, clock: time.Now}

	got, err := svc.SpawnOrchestrator(ctx, SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: old.ID})
	if err != nil {
		t.Fatalf("SpawnOrchestrator: %v", err)
	}
	if got.DisplayName != "Billing" {
		t.Fatalf("successor name = %q", got.DisplayName)
	}
	rec, _, err := store.GetSession(ctx, worker.ID)
	if err != nil || rec.OrchestratorSessionID != got.ID {
		t.Fatalf("worker link = %q err=%v, want %s", rec.OrchestratorSessionID, err, got.ID)
	}
	for id, want := range map[domain.WorkflowPlanID]domain.SessionID{running: got.ID, abandoned: old.ID} {
		p, err := store.GetWorkflowPlan(ctx, id)
		if err != nil || p.OrchestratorSessionID != want {
			t.Fatalf("plan %s owner = %q err=%v, want %s", id, p.OrchestratorSessionID, err, want)
		}
	}
}
