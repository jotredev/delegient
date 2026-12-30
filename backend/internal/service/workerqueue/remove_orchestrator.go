package workerqueue

import (
	"context"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// RemoveOrchestrator runs remove, which stops and deletes an orchestrator,
// without letting any of its queued tasks start meanwhile. remove calls
// cancelQueued once the orchestrator is stopped: from then on those tasks would
// start with nobody to coordinate them, even if the deletion fails. Until then
// they stay.
func (s *Service) RemoveOrchestrator(ctx context.Context, projectID domain.ProjectID, id domain.SessionID, remove func(cancelQueued func() error) error) error {
	s.setRemoving(projectID, id, true)
	defer func() {
		s.setRemoving(projectID, id, false)
		s.Nudge(projectID)
	}()
	return remove(func() error {
		// A cancelled request must not leave a stopped orchestrator's queue.
		return s.cancelQueuedBy(context.WithoutCancel(ctx), projectID, id)
	})
}

// QueuedBy lists the worker tasks an orchestrator has waiting.
func (s *Service) QueuedBy(ctx context.Context, projectID domain.ProjectID, id domain.SessionID) ([]domain.QueuedSpawn, error) {
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(entries, func(e domain.QueuedSpawn) bool { return e.Request.ParentSessionID != id }), nil
}

func (s *Service) cancelQueuedBy(ctx context.Context, projectID domain.ProjectID, id domain.SessionID) error {
	unlock := s.lockProject(projectID)
	defer unlock()
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Request.ParentSessionID != id || s.isStarting(e.ID) {
			continue
		}
		if _, err := s.d.Store.DeleteQueuedSpawn(ctx, e.ID); err != nil {
			return err
		}
		s.d.Log.Info("worker queue: task of a deleted orchestrator cancelled", "project", projectID, "issue", e.IssueNumber, "orchestrator", id)
	}
	return nil
}

// setRemoving holds or releases an orchestrator's queued tasks. It takes the
// project lock so no dispatch is halfway through claiming one.
func (s *Service) setRemoving(projectID domain.ProjectID, id domain.SessionID, on bool) {
	unlock := s.lockProject(projectID)
	defer unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		s.removing[id]++
		return
	}
	s.removing[id]--
	if s.removing[id] <= 0 {
		delete(s.removing, id)
	}
}

func (s *Service) isRemoving(id domain.SessionID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.removing[id] > 0
}
