package daemon

import (
	"context"
	"log/slog"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/observe/sentryobs"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	planningsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// planningTeardown removes a project's ideas along with its sessions. It embeds
// the session service so the project service keeps its optional views of it.
type planningTeardown struct {
	*sessionsvc.Service
	planning *planningsvc.Service
}

func (t planningTeardown) TeardownProject(ctx context.Context, project domain.ProjectID) error {
	if err := t.Service.TeardownProject(ctx, project); err != nil {
		return err
	}
	return t.planning.DeleteProject(ctx, project)
}

// newPlanning builds the planning service. A session manager that cannot write
// as the person leaves answers saved and undelivered.
func newPlanning(store *sqlite.Store, sessions *sessionsvc.Service, manager any, dataDir string, log *slog.Logger) *planningsvc.Service {
	messenger, _ := manager.(planningsvc.Messenger)
	return planningsvc.New(planningsvc.Deps{Store: store, Sessions: sessions, Messenger: messenger, DataDir: dataDir, Logger: log})
}

// newPlanningLauncher adds issue creation, launching and completion tracking.
// A tracker that cannot open issues, or no SCM credentials, leave those parts
// answering with an error.
func newPlanningLauncher(svc *planningsvc.Service, store *sqlite.Store, sessions *sessionsvc.Service, queue planningsvc.WorkerQueue, tracker ports.Tracker, gitlab config.GitLabConfig, log *slog.Logger) *planningsvc.Launcher {
	deps := planningsvc.LaunchDeps{Store: store, Sessions: sessions, Queue: queue}
	if issues, ok := tracker.(planningsvc.IssueTracker); ok {
		deps.Tracker = issues
	}
	if scm := newMultiSCMProvider(gitlab, log); scm != nil {
		deps.PullRequests = scm
	}
	return planningsvc.NewLauncher(svc, deps)
}

// startPlanningSweep follows launched ideas until ctx ends, and settles a chat
// as soon as its session changes, so an implemented one closes when its agent
// stops answering. The periodic sweep catches any change the queue drops.
func startPlanningSweep(ctx context.Context, launcher *planningsvc.Launcher, events *cdc.Broadcaster, log *slog.Logger) <-chan struct{} {
	done := make(chan struct{})
	changed := make(chan domain.SessionID, 64)
	unsubscribe := events.Subscribe(func(e cdc.Event) {
		if e.Type != cdc.EventSessionUpdated {
			return
		}
		select {
		case changed <- domain.SessionID(e.SessionID):
		default:
		}
	})
	go func() {
		defer unsubscribe()
		defer close(done)
		defer sentryobs.RecoverBackground()
		ticker := time.NewTicker(planningsvc.SweepEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				launcher.Sweep(ctx)
			case id := <-changed:
				if err := launcher.SettleChat(ctx, id); err != nil {
					log.Warn("planning: settle chat", "sessionID", id, "error", err)
				}
			}
		}
	}()
	return done
}
