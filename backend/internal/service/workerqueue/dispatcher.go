package workerqueue

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

// dispatchInterval is the safety pass over every queue, for a change no event
// reported.
const dispatchInterval = 30 * time.Second

// claimed is a queued entry taken off the queue to start, with its place held.
type claimed struct {
	entry   domain.QueuedSpawn
	release func()
}

// Start re-evaluates queues at once, then whenever a session or PR of a project
// changes, a Nudge arrives or the safety interval passes. stop unsubscribes and
// waits for the loop to exit.
func (s *Service) Start(ctx context.Context, sub interface {
	Subscribe(func(cdc.Event)) func()
}) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	unsubscribe := sub.Subscribe(func(e cdc.Event) {
		switch e.Type {
		case cdc.EventSessionCreated, cdc.EventSessionUpdated, cdc.EventPRCreated, cdc.EventPRUpdated:
			if e.ProjectID != "" {
				s.Nudge(domain.ProjectID(e.ProjectID))
			}
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.dispatchAll(ctx)
		ticker := time.NewTicker(dispatchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case p := <-s.nudge:
				if err := s.Dispatch(ctx, p); err != nil {
					s.d.Log.Warn("worker queue: dispatch", "project", p, "err", err)
				}
			case <-ticker.C:
				s.dispatchAll(ctx)
			}
		}
	}()
	return func() {
		unsubscribe()
		cancel()
		<-done
	}
}

// Nudge asks the running loop to re-evaluate a project's queue. It never
// blocks: a full buffer is covered by the safety interval.
func (s *Service) Nudge(projectID domain.ProjectID) {
	select {
	case s.nudge <- projectID:
	default:
	}
}

func (s *Service) dispatchAll(ctx context.Context) {
	projects, err := s.d.Store.ListQueuedProjects(ctx)
	if err != nil {
		s.d.Log.Warn("worker queue: list queued projects", "err", err)
		return
	}
	for _, p := range projects {
		if err := s.Dispatch(ctx, p); err != nil {
			s.d.Log.Warn("worker queue: dispatch", "project", p, "err", err)
		}
	}
}

// Dispatch starts every queued entry of a project that is ready, oldest first,
// while places remain. An entry waiting on dependencies does not hold back the
// ones behind it. It returns once the started spawns have returned.
func (s *Service) Dispatch(ctx context.Context, projectID domain.ProjectID) error {
	starts, err := s.claimReady(ctx, projectID)
	var wg sync.WaitGroup
	for _, c := range starts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.start(ctx, c)
		}()
	}
	wg.Wait()
	return err
}

func (s *Service) claimReady(ctx context.Context, projectID domain.ProjectID) ([]claimed, error) {
	unlock := s.lockProject(projectID)
	defer unlock()
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	if _, found, err := s.d.Projects.ProjectConfig(ctx, projectID); err != nil {
		return nil, err
	} else if !found {
		s.dropAll(ctx, projectID, entries)
		return nil, nil
	}
	capacity, err := s.Capacity(ctx, projectID)
	if err != nil {
		return nil, err
	}
	orchestrators, err := s.orchestrators(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reserved := s.reservedFor(projectID)
	var out []claimed
	for _, e := range entries {
		if s.isStarting(e.ID) || s.isRemoving(e.Request.ParentSessionID) {
			continue
		}
		reason, waiting := domain.QueueReason(""), []int(nil)
		if e.IssueNumber > 0 && isOrchestratorIn(orchestrators, e.Request.ParentSessionID) {
			w, inPlan, err := s.d.Dependencies.WaitingOn(ctx, projectID, e.IssueNumber)
			if err != nil {
				return out, err
			}
			if inPlan && len(w) > 0 {
				reason, waiting = domain.QueueReasonDependencies, w
			}
		}
		if reason == "" && capacity.Full(reserved) {
			reason = domain.QueueReasonCapacity
		}
		if reason != "" {
			if reason != e.Reason || !slices.Equal(waiting, e.WaitingOn) {
				if err := s.d.Store.SetQueuedSpawnReason(ctx, e.ID, reason, waiting); err != nil {
					return out, err
				}
			}
			continue
		}
		// The entry stays stored while it starts; only its outcome removes it.
		s.setStarting(e.ID, true)
		out = append(out, claimed{entry: e, release: s.reserve(projectID)})
		reserved++
	}
	return out, nil
}

func (s *Service) dropAll(ctx context.Context, projectID domain.ProjectID, entries []domain.QueuedSpawn) {
	for _, e := range entries {
		if _, err := s.d.Store.DeleteQueuedSpawn(ctx, e.ID); err != nil {
			s.d.Log.Warn("worker queue: drop entry of a gone project", "project", projectID, "entry", e.ID, "err", err)
		}
	}
	s.d.Log.Info("worker queue: dropped the queue of a project that is gone or archived", "project", projectID, "entries", len(entries))
}

func (s *Service) start(ctx context.Context, c claimed) {
	defer c.release()
	defer s.setStarting(c.entry.ID, false)
	if !s.stillWanted(ctx, c.entry) {
		return
	}
	sess, _, _, err := s.d.Sessions.Spawn(ctx, SpawnConfig(c.entry))
	if err != nil && (errors.Is(err, context.Canceled) || ctx.Err() != nil) {
		// The daemon is stopping: the task stays queued for its next run.
		s.d.Log.Info("worker queue: queued spawn cut short; it stays queued", "project", c.entry.ProjectID, "issue", c.entry.IssueNumber, "err", err)
		return
	}
	if _, delErr := s.d.Store.DeleteQueuedSpawn(context.WithoutCancel(ctx), c.entry.ID); delErr != nil {
		s.d.Log.Warn("worker queue: remove a started entry", "project", c.entry.ProjectID, "entry", c.entry.ID, "err", delErr)
	}
	if err != nil {
		s.d.Log.Warn("worker queue: queued spawn failed to start", "project", c.entry.ProjectID, "issue", c.entry.IssueNumber, "err", err)
		s.tellOrchestrator(ctx, c.entry, failedNotice(c.entry, err))
		return
	}
	s.d.Log.Info("worker queue: queued spawn started", "project", c.entry.ProjectID, "issue", c.entry.IssueNumber, "session", sess.ID)
	s.tellOrchestrator(ctx, c.entry, startedNotice(c.entry, sess.ID))
}

// stillWanted checks, right before an entry of Planning starts, that its plan is
// not implemented yet; that entry is removed. One that cannot be checked stays
// queued.
func (s *Service) stillWanted(ctx context.Context, e domain.QueuedSpawn) bool {
	if s.planImplemented == nil || !domain.IsPlanningRequestID(e.Request.ClientRequestID) {
		return true
	}
	done, err := s.planImplemented(ctx, e.ProjectID, e.Request.ClientRequestID)
	if err != nil {
		s.d.Log.Warn("worker queue: check the plan of a queued spawn; it stays queued", "project", e.ProjectID, "entry", e.ID, "err", err)
		return false
	}
	if !done {
		return true
	}
	if _, err := s.d.Store.DeleteQueuedSpawn(context.WithoutCancel(ctx), e.ID); err != nil {
		s.d.Log.Warn("worker queue: remove the entry of an implemented plan", "project", e.ProjectID, "entry", e.ID, "err", err)
	}
	return false
}

// PlanChanged drops the queued entries an orchestrator asked for whose
// sub-issues left its plan, without telling it: it removed them itself. Then it
// re-evaluates the project's queue.
func (s *Service) PlanChanged(ctx context.Context, projectID domain.ProjectID, removedIssues []int) {
	if len(removedIssues) > 0 {
		s.dropRemovedNodes(ctx, projectID, removedIssues)
	}
	s.Nudge(projectID)
}

func (s *Service) dropRemovedNodes(ctx context.Context, projectID domain.ProjectID, removedIssues []int) {
	unlock := s.lockProject(projectID)
	defer unlock()
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		s.d.Log.Warn("worker queue: list for plan change", "project", projectID, "err", err)
		return
	}
	orchestrators, err := s.orchestrators(ctx, projectID)
	if err != nil {
		s.d.Log.Warn("worker queue: list orchestrators for plan change", "project", projectID, "err", err)
		return
	}
	for _, e := range entries {
		if e.IssueNumber == 0 || !slices.Contains(removedIssues, e.IssueNumber) || !isOrchestratorIn(orchestrators, e.Request.ParentSessionID) {
			continue
		}
		if _, err := s.d.Store.DeleteQueuedSpawn(ctx, e.ID); err != nil {
			s.d.Log.Warn("worker queue: drop entry of a removed node", "project", projectID, "issue", e.IssueNumber, "err", err)
		}
	}
}

func (s *Service) orchestrators(ctx context.Context, projectID domain.ProjectID) ([]domain.Session, error) {
	return s.d.Sessions.List(ctx, sessionsvc.ListFilter{ProjectID: projectID, OrchestratorOnly: true})
}

func isOrchestratorIn(orchestrators []domain.Session, id domain.SessionID) bool {
	return id != "" && slices.ContainsFunc(orchestrators, func(o domain.Session) bool { return o.ID == id && o.Kind == domain.KindOrchestrator })
}

// SpawnConfig rebuilds the spawn request a queued entry kept.
func SpawnConfig(e domain.QueuedSpawn) ports.SpawnConfig {
	r := e.Request
	return ports.SpawnConfig{
		ProjectID: e.ProjectID, IssueID: r.IssueID, ParentSessionID: r.ParentSessionID, TrackerProvider: r.TrackerProvider,
		Kind: domain.KindWorker, Harness: r.Harness, Branch: r.Branch, BaseBranch: r.BaseBranch, RequestedMode: r.Mode,
		Prompt: r.Prompt, RequestedOutput: r.RequestedOutput, TaskType: r.TaskType, DisplayName: r.DisplayName, DisplayNameExplicit: r.DisplayNameExplicit,
		TerminateOnPRMerge: r.TerminateOnPRMerge, AgentConfig: ports.AgentConfig{Model: r.Model, Effort: r.Effort, Permissions: r.ApprovalMode},
		EffortOverride: r.EffortOverride, AgentAccountID: r.AccountID, Async: r.Async, FastMode: r.FastMode, AutoCompactWindow: r.AutoCompactWindow,
		ClientRequestID: r.ClientRequestID, ClientRequestHash: r.ClientRequestHash,
	}
}
