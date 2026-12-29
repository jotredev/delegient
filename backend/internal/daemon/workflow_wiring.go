package daemon

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/previewserver"
	workerqueue "github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// sessionReader is the session read model the workflow facts reader needs.
type sessionReader interface {
	Get(ctx context.Context, id domain.SessionID) (domain.Session, error)
}

// workflowSessions is the session service as the workflow needs it: the session
// read model and the sub-issue body read.
type workflowSessions interface {
	sessionReader
	workflowsvc.IssueBodyReader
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

// projectConfigs serves a project's configuration to the workflow read model.
type projectConfigs struct{ store *sqlite.Store }

func (p projectConfigs) ProjectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	rec, ok, err := p.store.GetProject(ctx, string(id))
	if err != nil || !ok {
		return domain.ProjectConfig{}, false, err
	}
	return rec.Config, true, nil
}

// serverRunRecorder keeps the preview servers' history in SQLite.
type serverRunRecorder struct{ store *sqlite.Store }

func (r serverRunRecorder) ServerStarted(ctx context.Context, run domain.ServerRun) (int64, error) {
	return r.store.StartServerRun(ctx, run)
}

func (r serverRunRecorder) ServerStopped(ctx context.Context, id int64, at time.Time, reason string) error {
	return r.store.StopServerRun(ctx, id, at, reason)
}

// wireServerHistory closes the runs a previous daemon left open (nothing it
// started can still be running under this process) and records the servers this
// one starts.
func wireServerHistory(ctx context.Context, store *sqlite.Store, preview interface{ SetRecorder(previewserver.Recorder) }, log *slog.Logger) {
	if n, err := store.CloseOpenServerRuns(ctx, time.Now().UTC(), "daemon_restart"); err != nil {
		log.Warn("close stale server runs", "err", err)
	} else if n > 0 {
		log.Info("closed stale server runs", "count", n)
	}
	preview.SetRecorder(serverRunRecorder{store: store})
}

// sessionActivityLog serves a session's tool calls and servers. It embeds the
// store for the list reads and adds the session mode lookup.
type sessionActivityLog struct{ *sqlite.Store }

// SessionMode reports a session's interface mode, or found=false when unknown.
func (l sessionActivityLog) SessionMode(ctx context.Context, id domain.SessionID) (domain.SessionMode, bool, error) {
	rec, found, err := l.GetSession(ctx, id)
	if err != nil || !found {
		return "", found, err
	}
	return domain.NormalizeSessionMode(rec.Mode), true, nil
}

// startWorkflow builds the workflow plan service and starts its tracker. The
// tracker reconciles every active plan once, then follows the CDC broadcaster.
// stop ends the tracker and must run before the store closes. The tracker is
// returned for the power reports and the crash recovery at boot.
func startWorkflow(ctx context.Context, store *sqlite.Store, sessions workflowSessions, queue workflowsvc.QueueHook, bcast *cdc.Broadcaster, log *slog.Logger) (*workflowsvc.Service, *workflowsvc.Tracker, func()) {
	facts := workflowsvc.NewSnapshotReader(workflowFacts{Store: store, sessions: sessions})
	tracker := workflowsvc.NewTracker(store, facts, time.Now, log)
	svc := workflowsvc.New(workflowsvc.Deps{
		Store:       store,
		Facts:       facts,
		Usage:       store,
		Projects:    projectConfigs{store: store},
		IssueBodies: sessions,
		Git:         &workflowsvc.ExecGit{},
		Reconciler:  tracker,
		Queue:       queue,
	})
	if err := tracker.Reconcile(ctx); err != nil {
		log.Warn("workflow tracker: initial reconcile failed", "err", err)
	}
	stop := tracker.Start(ctx, bcast)
	return svc, tracker, stop
}

// powerChanged is the POST /power hook: the desktop reports the Mac going to
// sleep or waking. Resume first records the sleep if its suspend notice was
// missed, then ends it.
func powerChanged(tracker *workflowsvc.Tracker) func(context.Context, bool, time.Time) error {
	return func(ctx context.Context, suspended bool, at time.Time) error {
		if err := tracker.Suspend(ctx, at); err != nil || suspended {
			return err
		}
		return tracker.Resume(ctx)
	}
}

// workflowDependencies answers the worker queue from the project's workflow
// plans, with the same rule as a node's waiting_deps state.
type workflowDependencies struct {
	plans interface {
		ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)
		ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
	}
	reader *workflowsvc.SnapshotReader
}

func (d workflowDependencies) WaitingOn(ctx context.Context, projectID domain.ProjectID, issueNumber int) ([]int, bool, error) {
	plans, err := d.plans.ListWorkflowPlans(ctx, projectID)
	if err != nil {
		return nil, false, err
	}
	return d.reader.WaitingOn(ctx, plans, issueNumber)
}

func (d workflowDependencies) IssuePart(ctx context.Context, projectID domain.ProjectID, base string) (bool, error) {
	if base == "" {
		return false, nil
	}
	plans, err := d.plans.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return false, err
	}
	return domain.IsIssueBranch(plans, projectID, base), nil
}

type queueSessions interface {
	workerqueue.Sessions
	workflowSessions
}

func newWorkerQueue(store *sqlite.Store, sessions queueSessions, log *slog.Logger) *workerqueue.Service {
	return workerqueue.New(workerqueue.Deps{
		Store:          store,
		Sessions:       sessions,
		Projects:       queueProjects{store: store},
		ClientRequests: store,
		Dependencies:   workflowDependencies{plans: store, reader: workflowsvc.NewSnapshotReader(workflowFacts{Store: store, sessions: sessions})},
		Log:            log,
	})
}

// queueProjects reads a project's settings for the worker queue. An archived
// project counts as gone, so its queue is dropped instead of started.
type queueProjects struct{ store *sqlite.Store }

func (p queueProjects) ProjectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	rec, ok, err := p.store.GetProject(ctx, string(id))
	if err != nil || !ok || !rec.ArchivedAt.IsZero() {
		return domain.ProjectConfig{}, false, err
	}
	return rec.Config, true, nil
}
