package workerqueue

import (
	"context"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

// noticeOrigin tags the queue's messages to orchestrators as Delegient's own.
const noticeOrigin = "delegient"

// taskLabel names a queued task to an agent: its sub-issue, else its name.
func taskLabel(e domain.QueuedSpawn) string {
	if e.IssueNumber > 0 {
		return fmt.Sprintf("#%d", e.IssueNumber)
	}
	return fmt.Sprintf("%q", e.Request.DisplayName)
}

func startedNotice(e domain.QueuedSpawn, id domain.SessionID) string {
	return fmt.Sprintf("Queued task %s started as session %s.", taskLabel(e), id)
}

func failedNotice(e domain.QueuedSpawn, err error) string {
	return fmt.Sprintf("Queued task %s failed to start: %s.", taskLabel(e), strings.TrimSuffix(err.Error(), "."))
}

func removedNotice(e domain.QueuedSpawn) string {
	return fmt.Sprintf("The user removed queued task %s from the queue. Do not spawn it again unless the user asks.", taskLabel(e))
}

// tellOrchestrator sends a notice to the orchestrator that asked for the task
// while it is live, else to the one the asking session belongs to, else to the
// project's newest live orchestrator. With none, the notice stays in the log
// only.
func (s *Service) tellOrchestrator(ctx context.Context, e domain.QueuedSpawn, text string) {
	if e.Request.ParentSessionID == "" {
		// The person queued it from the app; no orchestrator asked for it.
		s.d.Log.Info("worker queue: a task the user queued", "project", e.ProjectID, "notice", text)
		return
	}
	// Every session, not only orchestrators: the asker may be a worker.
	sessions, err := s.d.Sessions.List(ctx, sessionsvc.ListFilter{ProjectID: e.ProjectID})
	if err != nil {
		s.d.Log.Warn("worker queue: list orchestrators for a notice", "project", e.ProjectID, "err", err)
		return
	}
	var owner domain.SessionID
	for _, sess := range sessions {
		if sess.ID == e.Request.ParentSessionID {
			owner = sess.OrchestratorSessionID
		}
	}
	var to domain.Session
	found, rank := false, 0
	for _, o := range sessions {
		if o.Kind != domain.KindOrchestrator || o.IsTerminated || o.Activity.State == domain.ActivityExited {
			continue
		}
		r := 1
		switch o.ID {
		case e.Request.ParentSessionID:
			r = 3
		case owner:
			r = 2
		}
		if r > rank || (r == rank && o.CreatedAt.After(to.CreatedAt)) {
			to, found, rank = o, true, r
		}
	}
	if !found {
		s.d.Log.Info("worker queue: no live orchestrator to tell", "project", e.ProjectID, "notice", text)
		return
	}
	if err := s.d.Sessions.Send(ports.WithMessageOrigin(ctx, noticeOrigin), to.ID, text, nil); err != nil {
		s.d.Log.Warn("worker queue: tell orchestrator", "orchestrator", to.ID, "err", err)
	}
}
