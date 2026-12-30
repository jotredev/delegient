package daemon

import (
	"context"
	"log/slog"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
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
