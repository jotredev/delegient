package workerqueue

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

// Store keeps the queued spawns.
type Store interface {
	EnqueueSpawn(ctx context.Context, q domain.QueuedSpawn) (domain.QueuedSpawn, error)
	ListQueuedSpawns(ctx context.Context, projectID domain.ProjectID) ([]domain.QueuedSpawn, error)
	ListQueuedProjects(ctx context.Context) ([]domain.ProjectID, error)
	FindQueuedSpawnByIssue(ctx context.Context, projectID domain.ProjectID, issueNumber int) (domain.QueuedSpawn, bool, error)
	SetQueuedSpawnReason(ctx context.Context, id domain.QueuedSpawnID, reason domain.QueueReason, waitingOn []int) error
	DeleteQueuedSpawn(ctx context.Context, id domain.QueuedSpawnID) (bool, error)
}

// Sessions lists sessions on the read model, starts workers and messages
// orchestrators. The session service implements it.
type Sessions interface {
	List(ctx context.Context, filter sessionsvc.ListFilter) ([]domain.Session, error)
	Spawn(ctx context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error)
	Send(ctx context.Context, id domain.SessionID, message string, attachment *ports.SpawnAttachment) error
}

// ProjectConfigs reads a project's settings.
type ProjectConfigs interface {
	ProjectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error)
}

// Dependencies reports which sub-issues a sub-issue still waits for in the
// project's active workflow plans, inPlan being false when no plan has it, and
// reads the active plans.
type Dependencies interface {
	WaitingOn(ctx context.Context, projectID domain.ProjectID, issueNumber int) (waitingOn []int, inPlan bool, err error)
	ActivePlans(ctx context.Context) ([]domain.WorkflowPlan, error)
}

// ClientRequests finds the session a client request id already started.
type ClientRequests interface {
	GetSessionByClientRequestID(ctx context.Context, id string) (domain.SessionRecord, bool, error)
}

// Deps wires a Service.
type Deps struct {
	Store        Store
	Sessions     Sessions
	Projects     ProjectConfigs
	Dependencies Dependencies
	// ClientRequests lets a retry of a request that already started a session
	// through to Spawn, which replays it. Nil skips the check.
	ClientRequests ClientRequests
	Clock          func() time.Time
	Log            *slog.Logger
}

// Service admits spawns against a project's worker limit and starts queued
// ones. One mutex per project serializes the place check with the start or the
// enqueue; reservations count starts still in flight.
type Service struct {
	d        Deps
	mu       sync.Mutex
	locks    map[domain.ProjectID]*sync.Mutex
	reserved map[domain.ProjectID]int
	// starting holds the entries whose start is in flight: they stay in the
	// store until it succeeds or fails for good, so a stop never loses them.
	starting map[domain.QueuedSpawnID]bool
	// removing counts the deletes running per orchestrator; its entries wait.
	removing map[domain.SessionID]int
	nudge    chan domain.ProjectID
	// planImplemented says a queued launch of Planning has nothing left to do.
	planImplemented PlanCheck
}

// PlanCheck reports whether the plan behind a queued request of Planning is
// already implemented.
type PlanCheck func(ctx context.Context, project domain.ProjectID, clientRequestID string) (bool, error)

// SetPlanCheck installs the check. Call it during wiring, before Start.
func (s *Service) SetPlanCheck(check PlanCheck) { s.planImplemented = check }

// New returns a Service.
func New(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d, locks: map[domain.ProjectID]*sync.Mutex{}, reserved: map[domain.ProjectID]int{}, starting: map[domain.QueuedSpawnID]bool{}, removing: map[domain.SessionID]int{}, nudge: make(chan domain.ProjectID, 64)}
}

// AdmitInput is one spawn request seen by admission.
type AdmitInput struct {
	ProjectID       domain.ProjectID
	IssueNumber     int
	ParentSessionID domain.SessionID
	// WantsQueue is the app asking to wait in the queue when the project is full.
	WantsQueue     bool
	HasAttachments bool
	Kind           domain.SessionKind
	Request        domain.QueuedSpawnRequest
}

// Ticket is admission's answer. When Queued is false the caller starts the
// spawn now and calls Release once Spawn returns; Release is always set.
type Ticket struct {
	Queued   bool
	Entry    domain.QueuedSpawn
	Position int
	Capacity Capacity
	Release  func()
}

func noRelease() {}

// Admit decides whether a spawn starts now or waits in the project's queue.
// Only a worker spawn in a project, without attachments, asked for by an
// orchestrator or with WantsQueue, can wait. Plan dependencies hold only what
// an orchestrator asks for.
func (s *Service) Admit(ctx context.Context, in AdmitInput) (Ticket, error) {
	if in.Kind != domain.KindWorker || in.ProjectID == "" || in.HasAttachments {
		return Ticket{Release: noRelease}, nil
	}
	fromOrchestrator, err := s.isOrchestrator(ctx, in.ProjectID, in.ParentSessionID)
	if err != nil {
		return Ticket{}, err
	}
	if !fromOrchestrator && !in.WantsQueue {
		return Ticket{Release: noRelease}, nil
	}
	if replayed, err := s.alreadyStarted(ctx, in.Request.ClientRequestID); err != nil || replayed {
		return Ticket{Release: noRelease}, err
	}
	unlock := s.lockProject(in.ProjectID)
	defer unlock()

	if existing, ok, err := s.findExisting(ctx, in); err != nil {
		return Ticket{}, err
	} else if ok {
		return s.queuedTicket(ctx, existing)
	}
	if fromOrchestrator && in.IssueNumber > 0 {
		waiting, inPlan, err := s.d.Dependencies.WaitingOn(ctx, in.ProjectID, in.IssueNumber)
		if err != nil {
			return Ticket{}, err
		}
		if inPlan && len(waiting) > 0 {
			return s.enqueue(ctx, in, domain.QueueReasonDependencies, waiting)
		}
	}
	capacity, err := s.Capacity(ctx, in.ProjectID)
	if err != nil {
		return Ticket{}, err
	}
	ahead, err := s.waitingForPlace(ctx, in.ProjectID)
	if err != nil {
		return Ticket{}, err
	}
	if ahead || capacity.Full(s.reservedFor(in.ProjectID)) {
		return s.enqueue(ctx, in, domain.QueueReasonCapacity, nil)
	}
	return Ticket{Capacity: capacity, Release: s.reserve(in.ProjectID)}, nil
}

// Capacity counts the project's workers holding a place against its limit.
func (s *Service) Capacity(ctx context.Context, projectID domain.ProjectID) (Capacity, error) {
	cfg, _, err := s.d.Projects.ProjectConfig(ctx, projectID)
	if err != nil {
		return Capacity{}, fmt.Errorf("read worker limit of %s: %w", projectID, err)
	}
	limit, unlimited := cfg.WorkerLimit()
	workers, err := s.d.Sessions.List(ctx, sessionsvc.ListFilter{ProjectID: projectID, Kind: domain.KindWorker})
	if err != nil {
		return Capacity{}, fmt.Errorf("list workers of %s: %w", projectID, err)
	}
	active := 0
	for _, w := range workers {
		if domain.OccupiesWorkerPlace(w) {
			active++
		}
	}
	return Capacity{Active: active, Limit: limit, Unlimited: unlimited}, nil
}

func (s *Service) isOrchestrator(ctx context.Context, projectID domain.ProjectID, id domain.SessionID) (bool, error) {
	if id == "" {
		return false, nil
	}
	orchestrators, err := s.d.Sessions.List(ctx, sessionsvc.ListFilter{ProjectID: projectID, OrchestratorOnly: true})
	if err != nil {
		return false, fmt.Errorf("list orchestrators of %s: %w", projectID, err)
	}
	return slices.ContainsFunc(orchestrators, func(o domain.Session) bool { return o.ID == id && o.Kind == domain.KindOrchestrator }), nil
}

// waitingForPlace reports whether an earlier entry already waits for a place,
// so a new spawn queues behind it rather than taking the place first.
func (s *Service) waitingForPlace(ctx context.Context, projectID domain.ProjectID) (bool, error) {
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(entries, func(e domain.QueuedSpawn) bool { return e.Reason == domain.QueueReasonCapacity }), nil
}

func (s *Service) enqueue(ctx context.Context, in AdmitInput, reason domain.QueueReason, waiting []int) (Ticket, error) {
	entry, err := s.d.Store.EnqueueSpawn(ctx, domain.QueuedSpawn{
		ProjectID: in.ProjectID, IssueNumber: in.IssueNumber, Request: in.Request,
		Reason: reason, WaitingOn: waiting, CreatedAt: s.d.Clock(),
	})
	if err != nil {
		return Ticket{}, err
	}
	s.d.Log.Info("worker spawn queued", "project", in.ProjectID, "issue", in.IssueNumber, "reason", reason)
	return s.queuedTicket(ctx, entry)
}

func (s *Service) queuedTicket(ctx context.Context, entry domain.QueuedSpawn) (Ticket, error) {
	capacity, err := s.Capacity(ctx, entry.ProjectID)
	if err != nil {
		return Ticket{}, err
	}
	position, err := s.position(ctx, entry)
	if err != nil {
		return Ticket{}, err
	}
	return Ticket{Queued: true, Entry: entry, Position: position, Capacity: capacity, Release: noRelease}, nil
}

func (s *Service) position(ctx context.Context, entry domain.QueuedSpawn) (int, error) {
	entries, err := s.d.Store.ListQueuedSpawns(ctx, entry.ProjectID)
	if err != nil {
		return 0, err
	}
	for i, e := range entries {
		if e.ID == entry.ID {
			return i + 1, nil
		}
	}
	return 0, nil
}

func (s *Service) lockProject(projectID domain.ProjectID) func() {
	s.mu.Lock()
	l, ok := s.locks[projectID]
	if !ok {
		l = &sync.Mutex{}
		s.locks[projectID] = l
	}
	s.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (s *Service) reservedFor(projectID domain.ProjectID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reserved[projectID]
}

// reserve holds a place for a start in flight until the returned func runs.
func (s *Service) reserve(projectID domain.ProjectID) func() {
	s.mu.Lock()
	s.reserved[projectID]++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			if s.reserved[projectID] > 0 {
				s.reserved[projectID]--
			}
			s.mu.Unlock()
		})
	}
}

// alreadyStarted reports whether a client request id already started a
// session: its retry goes to Spawn, which replays that session.
func (s *Service) alreadyStarted(ctx context.Context, clientRequestID string) (bool, error) {
	if clientRequestID == "" || s.d.ClientRequests == nil {
		return false, nil
	}
	_, found, err := s.d.ClientRequests.GetSessionByClientRequestID(ctx, clientRequestID)
	return found, err
}

// findExisting returns the entry already queued for the same sub-issue or the
// same client request, so a repeated request never queues twice.
func (s *Service) findExisting(ctx context.Context, in AdmitInput) (domain.QueuedSpawn, bool, error) {
	if existing, ok, err := s.d.Store.FindQueuedSpawnByIssue(ctx, in.ProjectID, in.IssueNumber); err != nil || ok {
		return existing, ok, err
	}
	if in.Request.ClientRequestID == "" {
		return domain.QueuedSpawn{}, false, nil
	}
	entries, err := s.d.Store.ListQueuedSpawns(ctx, in.ProjectID)
	if err != nil {
		return domain.QueuedSpawn{}, false, err
	}
	for _, e := range entries {
		if e.Request.ClientRequestID == in.Request.ClientRequestID {
			return e, true, nil
		}
	}
	return domain.QueuedSpawn{}, false, nil
}

func (s *Service) isStarting(id domain.QueuedSpawnID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starting[id]
}

func (s *Service) setStarting(id domain.QueuedSpawnID, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		s.starting[id] = true
	} else {
		delete(s.starting, id)
	}
}
