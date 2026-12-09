package sessionmanager

import (
	"context"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// quitResumeStore remembers which sessions a quit stopped mid-work. The SQLite
// store provides it; a store without it simply never resumes anything.
type quitResumeStore interface {
	MarkSessionQuitResume(ctx context.Context, id domain.SessionID) error
	ListSessionQuitResume(ctx context.Context) ([]domain.SessionID, error)
	ClearSessionQuitResume(ctx context.Context) error
}

// planStore lists the orchestrator workflow plans still in progress. A store
// without it has no plans, so nothing is ever marked for resume.
type planStore interface {
	ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
}

func (m *Manager) activePlans(ctx context.Context) []domain.WorkflowPlan {
	store, ok := m.store.(planStore)
	if !ok {
		return nil
	}
	plans, err := store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		m.logger.Warn("resume: could not read the workflow plans", "error", err)
		return nil
	}
	return plans
}

// quitResumeSet returns the sessions a quit should bring back: every worker of
// an active workflow plan that is working (active), plus that plan's
// orchestrator. An idle or already-exited worker was not mid-work, and a worker
// that belongs to no plan is the person's own session, not something an
// orchestrator coordinates.
func quitResumeSet(records []domain.SessionRecord, plans []domain.WorkflowPlan) []domain.SessionID {
	byID := make(map[domain.SessionID]domain.SessionRecord, len(records))
	for _, rec := range records {
		byID[rec.ID] = rec
	}
	var marked []domain.SessionID
	for _, plan := range plans {
		withWork := false
		for _, node := range plan.Nodes {
			rec, ok := byID[node.WorkerSessionID]
			if node.Kind != domain.WorkflowNodeWorker || !ok || rec.Kind != domain.KindWorker ||
				rec.IsTerminated || rec.IsTaskPreparation || rec.Activity.State != domain.ActivityActive {
				continue
			}
			marked = append(marked, rec.ID)
			withWork = true
		}
		orch, ok := byID[plan.OrchestratorSessionID]
		if withWork && ok && orch.Kind == domain.KindOrchestrator && !orch.IsTerminated && !orch.IsTaskPreparation && orch.Activity.State != domain.ActivityExited {
			marked = append(marked, orch.ID)
		}
	}
	return marked
}

func (m *Manager) markQuitResume(ctx context.Context, records []domain.SessionRecord) {
	store, ok := m.store.(quitResumeStore)
	if !ok {
		return
	}
	for _, id := range quitResumeSet(records, m.activePlans(ctx)) {
		if err := store.MarkSessionQuitResume(ctx, id); err != nil {
			m.logger.Warn("quit: could not remember a working session to resume", "sessionID", id, "error", err)
		}
	}
}

// MarkCrashedPlanWorkers runs at boot, after agent processes were reconciled,
// with the plan workers that were working when the daemon last ran. Those whose
// agent is gone (a crash or power loss, not a planned restart, which leaves the
// agents running) are marked, with their plan's orchestrator, so
// ResumeQuitStoppedSessions brings them back through the same resume path as a
// quit.
func (m *Manager) MarkCrashedPlanWorkers(ctx context.Context, working []domain.SessionID) {
	store, ok := m.store.(quitResumeStore)
	if !ok {
		return
	}
	mark := func(id domain.SessionID) {
		if err := store.MarkSessionQuitResume(ctx, id); err != nil {
			m.logger.Warn("resume: could not remember a crashed session to resume", "sessionID", id, "error", err)
		}
	}
	plans := m.activePlans(ctx)
	for _, id := range working {
		rec, found, err := m.store.GetSession(ctx, id)
		if err != nil || !found || rec.IsTerminated || rec.Activity.State != domain.ActivityExited {
			continue
		}
		mark(id)
		for _, plan := range plans {
			for _, node := range plan.Nodes {
				if node.WorkerSessionID != id {
					continue
				}
				if orch, ok, err := m.store.GetSession(ctx, plan.OrchestratorSessionID); err == nil && ok && !orch.IsTerminated {
					mark(orch.ID)
				}
			}
		}
	}
}

// ResumeQuitStoppedSessions brings back what the last quit stopped mid-work: the
// project's orchestrator first, then its workers, each through the ordinary
// agent resume. It tells each orchestrator which workers were resumed so it
// continues its plan where it was, and returns the workers it resumed. A
// session that is already running, terminated, or gone is skipped, and the
// marks are cleared afterwards so a worker the person stops later stays stopped.
func (m *Manager) ResumeQuitStoppedSessions(ctx context.Context) ([]domain.SessionID, error) {
	store, ok := m.store.(quitResumeStore)
	if !ok {
		return nil, nil
	}
	return m.resumeQuitStopped(ctx, store,
		func(ctx context.Context, id domain.SessionID) error {
			_, err := m.ResumeAgentWithMode(ctx, id)
			return err
		},
		func(ctx context.Context, id domain.SessionID, message string) error {
			return m.Send(ctx, id, message, nil)
		})
}

// resumeQuitStopped is ResumeQuitStoppedSessions with the resume and send
// actions injected.
func (m *Manager) resumeQuitStopped(
	ctx context.Context,
	store quitResumeStore,
	resume func(context.Context, domain.SessionID) error,
	send func(context.Context, domain.SessionID, string) error,
) ([]domain.SessionID, error) {
	ids, err := store.ListSessionQuitResume(ctx)
	if err != nil {
		return nil, fmt.Errorf("resume after quit: list marks: %w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var orchestrators, workers []domain.SessionRecord
	for _, id := range ids {
		rec, found, err := m.store.GetSession(ctx, id)
		if err != nil {
			m.logger.Warn("resume after quit: load session failed", "sessionID", id, "error", err)
			continue
		}
		if !found || rec.IsTerminated || rec.Activity.State != domain.ActivityExited {
			continue
		}
		if rec.Kind == domain.KindOrchestrator {
			orchestrators = append(orchestrators, rec)
		} else {
			workers = append(workers, rec)
		}
	}
	resumedOrchestrator := map[domain.ProjectID]domain.SessionID{}
	for _, rec := range orchestrators {
		if err := resume(ctx, rec.ID); err != nil {
			m.logger.Warn("resume after quit: orchestrator not resumed", "sessionID", rec.ID, "error", err)
			continue
		}
		resumedOrchestrator[rec.ProjectID] = rec.ID
	}
	var resumed []domain.SessionID
	byProject := map[domain.ProjectID][]domain.SessionRecord{}
	for _, rec := range workers {
		if err := resume(ctx, rec.ID); err != nil {
			m.logger.Warn("resume after quit: worker not resumed", "sessionID", rec.ID, "error", err)
			continue
		}
		resumed = append(resumed, rec.ID)
		byProject[rec.ProjectID] = append(byProject[rec.ProjectID], rec)
	}
	for project, recs := range byProject {
		orchestrator, ok := resumedOrchestrator[project]
		if !ok {
			continue
		}
		if err := send(ctx, orchestrator, resumedWorkersMessage(recs)); err != nil {
			m.logger.Warn("resume after quit: orchestrator not told which workers resumed", "sessionID", orchestrator, "error", err)
		}
	}
	if err := store.ClearSessionQuitResume(ctx); err != nil {
		return resumed, fmt.Errorf("resume after quit: clear marks: %w", err)
	}
	return resumed, nil
}

func resumedWorkersMessage(recs []domain.SessionRecord) string {
	var b strings.Builder
	b.WriteString("Delegient was closed and has been reopened. These workers were working when it closed and have been resumed:\n")
	for _, rec := range recs {
		name := strings.TrimSpace(rec.DisplayName)
		if name == "" {
			name = "untitled"
		}
		fmt.Fprintf(&b, "- %s (%s)\n", rec.ID, name)
	}
	b.WriteString("Continue the plan where it was: check each worker's state and pull request, then carry on.")
	return b.String()
}
