package sessionmanager

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type memQuitResume struct {
	*fakeStore
	marks   map[domain.SessionID]bool
	cleared int
}

func (s *memQuitResume) MarkSessionQuitResume(_ context.Context, id domain.SessionID) error {
	if s.marks == nil {
		s.marks = map[domain.SessionID]bool{}
	}
	s.marks[id] = true
	return nil
}

func (s *memQuitResume) ListSessionQuitResume(context.Context) ([]domain.SessionID, error) {
	ids := make([]domain.SessionID, 0, len(s.marks))
	for id := range s.marks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func (s *memQuitResume) ClearSessionQuitResume(context.Context) error {
	s.marks = nil
	s.cleared++
	return nil
}

func rec(id string, kind domain.SessionKind, project string, state domain.ActivityState) domain.SessionRecord {
	return domain.SessionRecord{ID: domain.SessionID(id), ProjectID: domain.ProjectID(project), Kind: kind, Activity: domain.Activity{State: state}}
}

func TestQuitResumeSetMarksWorkingWorkersAndTheirOrchestrator(t *testing.T) {
	got := quitResumeSet([]domain.SessionRecord{
		rec("orch", domain.KindOrchestrator, "p", domain.ActivityIdle),
		rec("w-active", domain.KindWorker, "p", domain.ActivityActive),
		rec("w-idle", domain.KindWorker, "p", domain.ActivityIdle),
		rec("w-exited", domain.KindWorker, "p", domain.ActivityExited),
		rec("w-other-project", domain.KindWorker, "q", domain.ActivityActive), // no orchestrator in q
		func() domain.SessionRecord {
			r := rec("w-terminated", domain.KindWorker, "p", domain.ActivityActive)
			r.IsTerminated = true
			return r
		}(),
	})
	slices.Sort(got)
	if want := []domain.SessionID{"orch", "w-active"}; !slices.Equal(got, want) {
		t.Fatalf("marked = %v, want %v", got, want)
	}
	if got := quitResumeSet([]domain.SessionRecord{rec("orch", domain.KindOrchestrator, "p", domain.ActivityIdle)}); len(got) != 0 {
		t.Fatalf("an orchestrator with no working worker has nothing to resume: %v", got)
	}
}

func TestStopAgentsForQuitMarksWorkingPlanSessions(t *testing.T) {
	manager, base, runtime, _ := newManager()
	store := &memQuitResume{fakeStore: base}
	manager.store = store
	for _, r := range []domain.SessionRecord{
		rec("mer-orch", domain.KindOrchestrator, "mer", domain.ActivityIdle),
		rec("mer-1", domain.KindWorker, "mer", domain.ActivityActive),
	} {
		r.Harness = domain.HarnessCodex
		r.Metadata = domain.SessionMetadata{WorkspacePath: "/ws/" + string(r.ID), Branch: "ao/" + string(r.ID), RuntimeHandleID: "tmux-" + string(r.ID), RuntimeLaunchID: "l"}
		base.sessions[r.ID] = r
	}
	runtime.aliveByHandle = map[string]bool{"tmux-mer-orch": true, "tmux-mer-1": true}
	if err := manager.StopAgentsForQuit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !store.marks["mer-1"] || !store.marks["mer-orch"] || len(store.marks) != 2 {
		t.Fatalf("marks = %v", store.marks)
	}
}

func TestResumeQuitStoppedResumesOrchestratorThenWorkersAndTellsIt(t *testing.T) {
	manager, base, _, _ := newManager()
	store := &memQuitResume{fakeStore: base, marks: map[domain.SessionID]bool{"orch": true, "w1": true, "w2": true, "w-running": true, "w-fails": true, "gone": true}}
	manager.store = store
	for _, r := range []domain.SessionRecord{
		rec("orch", domain.KindOrchestrator, "p", domain.ActivityExited),
		rec("w1", domain.KindWorker, "p", domain.ActivityExited),
		rec("w2", domain.KindWorker, "p", domain.ActivityExited),
		rec("w-running", domain.KindWorker, "p", domain.ActivityActive), // came back by itself
		rec("w-fails", domain.KindWorker, "p", domain.ActivityExited),
	} {
		base.sessions[r.ID] = r
	}
	var order []domain.SessionID
	resume := func(_ context.Context, id domain.SessionID) error {
		order = append(order, id)
		if id == "w-fails" {
			return errors.New("workspace missing")
		}
		return nil
	}
	var sentTo domain.SessionID
	var sent string
	send := func(_ context.Context, id domain.SessionID, message string) error {
		sentTo, sent = id, message
		return nil
	}
	resumed, err := manager.resumeQuitStopped(context.Background(), store, resume, send)
	if err != nil {
		t.Fatal(err)
	}
	if want := []domain.SessionID{"orch", "w-fails", "w1", "w2"}; !slices.Equal(order, want) {
		t.Fatalf("resume order = %v, want the orchestrator first: %v", order, want)
	}
	if want := []domain.SessionID{"w1", "w2"}; !slices.Equal(resumed, want) {
		t.Fatalf("resumed = %v, want %v", resumed, want)
	}
	if sentTo != "orch" || !strings.Contains(sent, "w1") || !strings.Contains(sent, "w2") || strings.Contains(sent, "w-fails") || strings.Contains(sent, "w-running") {
		t.Fatalf("message to %s = %q", sentTo, sent)
	}
	if store.cleared != 1 || len(store.marks) != 0 {
		t.Fatalf("marks must be cleared once so a later stop stays stopped: cleared=%d marks=%v", store.cleared, store.marks)
	}
}

func TestResumeQuitStoppedDoesNothingWithoutMarksOrOrchestrator(t *testing.T) {
	manager, base, _, _ := newManager()
	store := &memQuitResume{fakeStore: base}
	manager.store = store
	called := false
	resume := func(context.Context, domain.SessionID) error { called = true; return nil }
	send := func(context.Context, domain.SessionID, string) error { called = true; return nil }
	if got, err := manager.resumeQuitStopped(context.Background(), store, resume, send); err != nil || len(got) != 0 || called {
		t.Fatalf("no marks: resumed=%v err=%v called=%v", got, err, called)
	}

	// The orchestrator is gone: its workers still resume, but nobody is told.
	store.marks = map[domain.SessionID]bool{"w1": true}
	base.sessions["w1"] = rec("w1", domain.KindWorker, "p", domain.ActivityExited)
	told := false
	send = func(context.Context, domain.SessionID, string) error { told = true; return nil }
	got, err := manager.resumeQuitStopped(context.Background(), store, func(context.Context, domain.SessionID) error { return nil }, send)
	if err != nil || !slices.Equal(got, []domain.SessionID{"w1"}) || told {
		t.Fatalf("resumed=%v err=%v told=%v", got, err, told)
	}
}
