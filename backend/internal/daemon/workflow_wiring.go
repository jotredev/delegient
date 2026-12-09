package daemon

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// sessionReader is the session read model the workflow facts reader needs.
type sessionReader interface {
	Get(ctx context.Context, id domain.SessionID) (domain.Session, error)
}

// workflowFacts feeds the workflow tracker and read model. It embeds the store
// for the plain reads and overrides GetSession to return the derived session
// read model (status included) with a found flag.
type workflowFacts struct {
	*sqlite.Store
	sessions sessionReader
}

// GetSession returns the derived session, or found=false when it is unknown.
func (w workflowFacts) GetSession(ctx context.Context, id domain.SessionID) (domain.Session, bool, error) {
	sess, err := w.sessions.Get(ctx, id)
	if err != nil {
		var apiErr *apierr.Error
		if errors.As(err, &apiErr) && apiErr.Kind == apierr.KindNotFound {
			return domain.Session{}, false, nil
		}
		return domain.Session{}, false, err
	}
	return sess, true, nil
}

// startWorkflow builds the workflow plan service and starts its tracker. The
// tracker reconciles every active plan once, then follows the CDC broadcaster.
// stop ends the tracker and must run before the store closes.
func startWorkflow(ctx context.Context, store *sqlite.Store, sessions sessionReader, bcast *cdc.Broadcaster, log *slog.Logger) (*workflowsvc.Service, func()) {
	facts := workflowsvc.NewSnapshotReader(workflowFacts{Store: store, sessions: sessions})
	tracker := workflowsvc.NewTracker(store, facts, time.Now, log)
	svc := workflowsvc.New(workflowsvc.Deps{
		Store:      store,
		Facts:      facts,
		Usage:      store,
		Reconciler: tracker,
		// Reviewer rule checks arrive with issue #31; until then every review
		// run reports ruleChecksAvailable:false.
		RuleChecks: workflowsvc.UnavailableRuleChecks{},
	})
	if err := tracker.Reconcile(ctx); err != nil {
		log.Warn("workflow tracker: initial reconcile failed", "err", err)
	}
	stop := tracker.Start(ctx, bcast)
	return svc, stop
}
