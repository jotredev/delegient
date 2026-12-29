package workerqueue

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

// memStore is an in-memory queue store with the same contract as the SQLite one.
type memStore struct {
	mu      sync.Mutex
	next    int64
	entries map[domain.QueuedSpawnID]domain.QueuedSpawn
}

func newMemStore() *memStore {
	return &memStore{entries: map[domain.QueuedSpawnID]domain.QueuedSpawn{}}
}

func (m *memStore) EnqueueSpawn(_ context.Context, q domain.QueuedSpawn) (domain.QueuedSpawn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if q.IssueNumber > 0 && e.ProjectID == q.ProjectID && e.IssueNumber == q.IssueNumber {
			return domain.QueuedSpawn{}, fmt.Errorf("UNIQUE constraint failed")
		}
	}
	m.next++
	q.ID = domain.QueuedSpawnID(m.next)
	if q.WaitingOn == nil {
		q.WaitingOn = []int{}
	}
	m.entries[q.ID] = q
	return q, nil
}

func (m *memStore) ListQueuedSpawns(_ context.Context, p domain.ProjectID) ([]domain.QueuedSpawn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.QueuedSpawn
	for _, e := range m.entries {
		if e.ProjectID == p {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (m *memStore) ListQueuedProjects(context.Context) ([]domain.ProjectID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[domain.ProjectID]bool{}
	var out []domain.ProjectID
	for _, e := range m.entries {
		if !seen[e.ProjectID] {
			seen[e.ProjectID] = true
			out = append(out, e.ProjectID)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func (m *memStore) FindQueuedSpawnByIssue(_ context.Context, p domain.ProjectID, n int) (domain.QueuedSpawn, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if n > 0 && e.ProjectID == p && e.IssueNumber == n {
			return e, true, nil
		}
	}
	return domain.QueuedSpawn{}, false, nil
}

func (m *memStore) SetQueuedSpawnReason(_ context.Context, id domain.QueuedSpawnID, r domain.QueueReason, w []int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return nil
	}
	if w == nil {
		w = []int{}
	}
	e.Reason, e.WaitingOn = r, w
	m.entries[id] = e
	return nil
}

func (m *memStore) DeleteQueuedSpawn(_ context.Context, id domain.QueuedSpawnID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.entries[id]
	delete(m.entries, id)
	return ok, nil
}

// fakeSessions lists sessions, records spawns and messages.
type fakeSessions struct {
	mu       sync.Mutex
	sessions []domain.Session
	spawned  []ports.SpawnConfig
	spawnErr error
	sent     []sentMessage
	nextNum  int
}

type sentMessage struct {
	to   domain.SessionID
	text string
	ctx  context.Context
}

func (f *fakeSessions) List(_ context.Context, filter sessionsvc.ListFilter) ([]domain.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.Session
	for _, s := range f.sessions {
		if filter.ProjectID != "" && s.ProjectID != filter.ProjectID {
			continue
		}
		if filter.OrchestratorOnly && s.Kind != domain.KindOrchestrator {
			continue
		}
		if filter.Kind == domain.KindWorker && s.Kind == domain.KindOrchestrator {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

func (f *fakeSessions) Spawn(_ context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.spawnErr != nil {
		return domain.Session{}, 0, 0, f.spawnErr
	}
	f.spawned = append(f.spawned, cfg)
	f.nextNum++
	s := worker(domain.SessionID(fmt.Sprintf("%s-w%d", cfg.ProjectID, f.nextNum)), cfg.ProjectID, domain.StatusWorking)
	s.IssueID = cfg.IssueID
	f.sessions = append(f.sessions, s)
	return s, 0, 0, nil
}

func (f *fakeSessions) Send(ctx context.Context, id domain.SessionID, message string, _ *ports.SpawnAttachment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMessage{to: id, text: message, ctx: ctx})
	return nil
}

func (f *fakeSessions) setStatus(id domain.SessionID, status domain.SessionStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.sessions {
		if f.sessions[i].ID == id {
			f.sessions[i].Status = status
		}
	}
}

func (f *fakeSessions) spawnCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.spawned)
}

func (f *fakeSessions) messages() []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentMessage(nil), f.sent...)
}

func worker(id domain.SessionID, p domain.ProjectID, status domain.SessionStatus) domain.Session {
	s := domain.Session{Status: status}
	s.ID, s.ProjectID, s.Kind = id, p, domain.KindWorker
	return s
}

func orchestrator(id domain.SessionID, p domain.ProjectID) domain.Session {
	s := domain.Session{Status: domain.StatusWorking}
	s.ID, s.ProjectID, s.Kind = id, p, domain.KindOrchestrator
	s.CreatedAt = time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	return s
}

type fakeProjects map[domain.ProjectID]domain.ProjectConfig

func (f fakeProjects) ProjectConfig(_ context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	c, ok := f[id]
	return c, ok, nil
}

// fakeDeps answers WaitingOn from a fixed map of sub-issue to awaited issues.
type fakeDeps struct {
	mu      sync.Mutex
	waiting map[int][]int
	// planReads counts the reads of the active plans.
	planReads int
}

func (f *fakeDeps) WaitingOn(_ context.Context, _ domain.ProjectID, issue int) ([]int, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w, ok := f.waiting[issue]
	return append([]int{}, w...), ok, nil
}

func (f *fakeDeps) ActivePlans(context.Context) ([]domain.WorkflowPlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planReads++
	return []domain.WorkflowPlan{{ProjectID: "p", IssueBranch: "feat/19"}}, nil
}

func (f *fakeDeps) set(issue int, waiting []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting[issue] = waiting
}

func limitOf(n int) domain.ProjectConfig { return domain.ProjectConfig{MaxParallelWorkers: &n} }

type harness struct {
	svc      *Service
	store    *memStore
	sessions *fakeSessions
	deps     *fakeDeps
}

func newHarness(limit int, active int) *harness {
	sessions := &fakeSessions{sessions: []domain.Session{orchestrator("p-orch", "p")}}
	for i := range active {
		sessions.sessions = append(sessions.sessions, worker(domain.SessionID(fmt.Sprintf("p-a%d", i+1)), "p", domain.StatusWorking))
	}
	h := &harness{store: newMemStore(), sessions: sessions, deps: &fakeDeps{waiting: map[int][]int{}}}
	h.svc = New(Deps{
		Store: h.store, Sessions: sessions, Projects: fakeProjects{"p": limitOf(limit)}, Dependencies: h.deps,
		Clock: func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) },
	})
	return h
}

func fromOrchestrator(issue int) AdmitInput {
	return AdmitInput{ProjectID: "p", IssueNumber: issue, ParentSessionID: "p-orch", Kind: domain.KindWorker,
		Request: domain.QueuedSpawnRequest{IssueID: domain.IssueID(fmt.Sprint(issue)), ParentSessionID: "p-orch", DisplayName: fmt.Sprintf("task %d", issue)}}
}
