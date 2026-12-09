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

// quitResumeSet returns the sessions a quit should bring back: every worker
// that is working (active) in a project whose orchestrator is live, plus that
// orchestrator. An idle or already-exited worker was not mid-work, and a
// project with no live orchestrator has no plan to continue.
func quitResumeSet(records []domain.SessionRecord) []domain.SessionID {
	orchestrators := map[domain.ProjectID]domain.SessionID{}
	for _, rec := range records {
		if rec.Kind == domain.KindOrchestrator && !rec.IsTerminated && !rec.IsTaskPreparation && rec.Activity.State != domain.ActivityExited {
			orchestrators[rec.ProjectID] = rec.ID
		}
	}
	var marked []domain.SessionID
	withWork := map[domain.ProjectID]bool{}
	for _, rec := range records {
		if rec.Kind != domain.KindWorker || rec.IsTerminated || rec.IsTaskPreparation || rec.Activity.State != domain.ActivityActive {
			continue
		}
		if _, ok := orchestrators[rec.ProjectID]; !ok {
			continue
		}
		marked = append(marked, rec.ID)
		withWork[rec.ProjectID] = true
	}
	for project := range withWork {
		marked = append(marked, orchestrators[project])
	}
	return marked
}

func (m *Manager) markQuitResume(ctx context.Context, records []domain.SessionRecord) {
	store, ok := m.store.(quitResumeStore)
	if !ok {
		return
	}
	for _, id := range quitResumeSet(records) {
		if err := store.MarkSessionQuitResume(ctx, id); err != nil {
			m.logger.Warn("quit: could not remember a working session to resume", "sessionID", id, "error", err)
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
