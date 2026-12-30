package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
)

// Why deleting an orchestrator would lose work.
const (
	PendingWorking   = "working"
	PendingWaiting   = "waiting"
	PendingUnmerged  = "unmerged"
	PendingOpenPR    = "open_pr"
	PendingDirty     = "dirty"
	PendingQueued    = "queued"
	PendingUnchecked = "unchecked"
)

// DeletionItem is one piece of work a deletion would lose.
type DeletionItem struct {
	// Key identifies exactly what the person was shown, so that work which
	// appears later is not covered by an earlier confirmation.
	Key       string
	Cause     string
	SessionID domain.SessionID
	// Name is the session's, or the queued task's.
	Name string
	// Detail is the branch or pull request.
	Detail string
}

// DeletionCheck is what deleting an orchestrator takes with it.
type DeletionCheck struct {
	Workers int
	Pending []DeletionItem
	// KeptHistories are Claude Code histories left because they may not be theirs.
	KeptHistories []string
}

// QueuedTask is one of the orchestrator's tasks that has not started.
type QueuedTask struct {
	ID    int64
	Label string
}

// DeleteOrchestratorOptions adjust DeleteOrchestrator.
type DeleteOrchestratorOptions struct {
	// Acknowledged holds the keys of the pending work the person accepted to
	// lose.
	Acknowledged []string
	// KeepArtifacts keeps their files on the Artifacts page.
	KeepArtifacts bool
	// Queued, when set, lists its tasks that have not started.
	Queued func(context.Context) ([]QueuedTask, error)
	// Stopped, when set, runs once the orchestrator is stopped, to cancel its
	// queued tasks.
	Stopped func() error
}

// Both are optional so focused fakes keep implementing the stable commander
// surface.
type sessionWorkInspector interface {
	InspectSessionWork(ctx context.Context, id domain.SessionID, merged []string) (sessionmanager.SessionWork, error)
}

// buildCacheReclaimer frees an orchestrator's build cache.
type buildCacheReclaimer interface {
	ReclaimBuildCache(ctx context.Context, orchestrator domain.SessionID)
}

// reclaimBuildCache frees the cache of an orchestrator that stopped. Anything
// else has none of its own.
func (s *Service) reclaimBuildCache(ctx context.Context, id domain.SessionID) {
	reclaimer, ok := s.manager.(buildCacheReclaimer)
	if !ok || s.store == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if rec, found, err := s.store.GetSession(ctx, id); err == nil && found && rec.Kind == domain.KindOrchestrator {
		reclaimer.ReclaimBuildCache(ctx, id)
	}
}

type sessionReleaser interface {
	ReleaseSessionForDelete(ctx context.Context, id domain.SessionID, force bool) error
}

// sessionHistorian reports the agent histories a deletion would leave behind.
type sessionHistorian interface {
	SessionHistories(ctx context.Context, id domain.SessionID) ([]string, error)
}

// CheckOrchestratorDeletion lists the work that deleting an orchestrator would
// lose. It changes nothing. What cannot be checked counts as pending.
func (s *Service) CheckOrchestratorDeletion(ctx context.Context, id domain.SessionID, queued []QueuedTask) (DeletionCheck, error) {
	orchestrator, err := s.orchestratorRecord(ctx, id)
	if err != nil {
		return DeletionCheck{}, err
	}
	workers, err := s.orchestratorWorkers(ctx, orchestrator)
	if err != nil {
		return DeletionCheck{}, err
	}
	project, _, err := s.store.GetProject(ctx, string(orchestrator.ProjectID))
	if err != nil {
		return DeletionCheck{}, toAPIError(err)
	}
	defaultBranch := strings.TrimPrefix(project.Config.WorktreeBaseBranch(), "origin/")

	check := DeletionCheck{Workers: len(workers), Pending: []DeletionItem{}}
	family := append([]domain.SessionRecord{orchestrator}, workers...)
	// A worker's commits can reach the default branch inside another's pull
	// request, so every one's merged pull requests count for all of them.
	prs := make([][]domain.PullRequest, len(family))
	unread := make([]bool, len(family))
	var merged []string
	for i, rec := range family {
		list, err := s.store.ListPRsBySession(ctx, rec.ID)
		prs[i], unread[i] = list, err != nil
		for _, pr := range list {
			if mergedIntoDefault(pr, defaultBranch) {
				merged = append(merged, pr.HeadSHA)
			}
		}
	}
	for i, rec := range family {
		if historian, ok := s.manager.(sessionHistorian); ok {
			kept, err := historian.SessionHistories(ctx, rec.ID)
			unread[i] = unread[i] || err != nil
			check.KeptHistories = append(check.KeptHistories, kept...)
		}
		check.Pending = append(check.Pending, s.pendingWork(ctx, rec, prs[i], unread[i], merged)...)
	}
	for _, task := range queued {
		check.Pending = append(check.Pending, DeletionItem{
			Key: fmt.Sprintf("%s:%d", PendingQueued, task.ID), Cause: PendingQueued, Name: task.Label,
		})
	}
	return check, nil
}

func (s *Service) pendingWork(ctx context.Context, rec domain.SessionRecord, prs []domain.PullRequest, unchecked bool, merged []string) []DeletionItem {
	var items []DeletionItem
	add := func(cause, detail, version string) {
		name := rec.DisplayName
		if name == "" {
			name = string(rec.ID)
		}
		items = append(items, DeletionItem{
			Key:   strings.Join([]string{cause, string(rec.ID), detail, version}, ":"),
			Cause: cause, SessionID: rec.ID, Name: name, Detail: detail,
		})
	}
	if !rec.IsTerminated {
		switch current, err := s.toSession(ctx, rec); {
		case err != nil:
			unchecked = true
		case current.Status == domain.StatusWorking:
			add(PendingWorking, "", "")
		case current.Status == domain.StatusNeedsInput:
			add(PendingWaiting, "", "")
		}
	}
	for _, pr := range prs {
		if !pr.Merged && !pr.Closed {
			add(PendingOpenPR, fmt.Sprintf("#%d", pr.Number), pr.HeadSHA)
		}
	}
	if inspector, ok := s.manager.(sessionWorkInspector); ok {
		work, err := inspector.InspectSessionWork(ctx, rec.ID, merged)
		if err != nil {
			unchecked = true
		}
		if work.Dirty {
			add(PendingDirty, "", "")
		}
		for _, branch := range work.Branches {
			detail := branch.Branch
			if branch.Repo != "" {
				detail = branch.Repo + "/" + detail
			}
			add(PendingUnmerged, detail, branch.HeadSHA)
		}
	}
	if unchecked {
		add(PendingUnchecked, "", "")
	}
	return items
}

// mergedIntoDefault reports a pull request the default branch already took.
func mergedIntoDefault(pr domain.PullRequest, defaultBranch string) bool {
	intoDefault := pr.TargetBranch == defaultBranch
	if defaultBranch == "" {
		intoDefault = pr.TargetBranch == "main" || pr.TargetBranch == "master"
	}
	return pr.Merged && pr.HeadSHA != "" && intoDefault
}

// uncovered reports pending work the person was not told about. Telling them a
// session is working, or waiting, covers whatever it still writes.
func uncovered(check DeletionCheck, acknowledged []string) bool {
	busy := map[string]bool{}
	for _, key := range acknowledged {
		cause, rest, _ := strings.Cut(key, ":")
		if cause == PendingWorking || cause == PendingWaiting {
			id, _, _ := strings.Cut(rest, ":")
			busy[id] = true
		}
	}
	return slices.ContainsFunc(check.Pending, func(item DeletionItem) bool {
		return !slices.Contains(acknowledged, item.Key) && !busy[string(item.SessionID)]
	})
}

var errOrchestratorWorkChanged = apierr.Conflict("ORCHESTRATOR_WORK_CHANGED",
	"There is pending work you have not confirmed, so it was not deleted.", nil)

// DeleteOrchestrator is the single place that deletes an orchestrator and all
// it owns: itself, its workers and reviewers, and everything they take up on
// this computer. It stops the orchestrator, cancels its queue, stops and
// deletes its workers, and deletes it last, so that after a failure it remains,
// archived at worst, and the call can be repeated. Pending work the person did
// not acknowledge stops it before anything is lost.
func (s *Service) DeleteOrchestrator(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
	orchestrator, err := s.orchestratorRecord(ctx, id)
	if err != nil {
		return err
	}
	confirm := func(ctx context.Context) error {
		var queued []QueuedTask
		if opts.Queued != nil {
			if queued, err = opts.Queued(ctx); err != nil {
				return toAPIError(err)
			}
		}
		check, err := s.CheckOrchestratorDeletion(ctx, id, queued)
		if err != nil {
			return err
		}
		if uncovered(check, opts.Acknowledged) {
			return errOrchestratorWorkChanged
		}
		return nil
	}
	if err := confirm(ctx); err != nil {
		return err
	}
	if !orchestrator.IsTerminated {
		if _, err := s.kill(ctx, id); err != nil {
			return err
		}
	}
	// Stopping has begun: a caller giving up must not leave it half done.
	ctx = context.WithoutCancel(ctx)
	if opts.Stopped != nil {
		if err := opts.Stopped(); err != nil {
			return err
		}
	}
	workers, err := s.orchestratorWorkers(ctx, orchestrator)
	if err != nil {
		return err
	}
	for _, worker := range workers {
		if worker.IsTerminated {
			continue
		}
		if _, err := s.Kill(ctx, worker.ID); err != nil {
			return incompleteDeletion(worker, err)
		}
	}
	// Nothing of it runs now, so this reading is final.
	if err := confirm(ctx); err != nil {
		return err
	}
	for _, worker := range workers {
		if err := s.purgeSession(ctx, worker.ID, opts); err != nil {
			return incompleteDeletion(worker, err)
		}
	}
	// A spawn that was in flight when it was stopped.
	if left, err := s.orchestratorWorkers(ctx, orchestrator); err != nil {
		return err
	} else if len(left) > 0 {
		return errOrchestratorWorkChanged
	}
	// Nothing of it runs now, and its record still names its cache.
	s.reclaimBuildCache(ctx, id)
	if err := s.purgeSession(ctx, id, opts); err != nil {
		return incompleteDeletion(orchestrator, err)
	}
	return nil
}

// purgeSession deletes one stopped session and what it takes up on disk. It is
// forced, losing uncommitted changes, only when the person accepted losing
// that session's work.
func (s *Service) purgeSession(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
	if releaser, ok := s.manager.(sessionReleaser); ok {
		force := slices.ContainsFunc(opts.Acknowledged, func(key string) bool {
			parts := strings.SplitN(key, ":", 3)
			return len(parts) > 1 && parts[1] == string(id) &&
				slices.Contains([]string{PendingDirty, PendingWorking, PendingWaiting, PendingUnchecked}, parts[0])
		})
		if err := releaser.ReleaseSessionForDelete(ctx, id, force); err != nil {
			return toAPIError(err)
		}
	}
	var err error
	if opts.KeepArtifacts {
		err = s.DeleteKeepingArtifacts(ctx, id, true)
	} else {
		err = s.Delete(ctx, id, true)
	}
	var apiErr *apierr.Error
	if errors.As(err, &apiErr) && apiErr.Kind == apierr.KindNotFound {
		return nil
	}
	return err
}

func incompleteDeletion(rec domain.SessionRecord, cause error) error {
	name := rec.DisplayName
	if name == "" {
		name = string(rec.ID)
	}
	return apierr.Conflict("ORCHESTRATOR_DELETE_INCOMPLETE",
		fmt.Sprintf("%s could not be deleted: %v", name, cause), nil)
}

func (s *Service) orchestratorRecord(ctx context.Context, id domain.SessionID) (domain.SessionRecord, error) {
	rec, found, err := s.store.GetSession(ctx, id)
	if err != nil {
		return rec, toAPIError(err)
	}
	if !found {
		return rec, apierr.NotFound("SESSION_NOT_FOUND", "Unknown session")
	}
	if rec.Kind != domain.KindOrchestrator {
		return rec, apierr.Invalid("SESSION_NOT_ORCHESTRATOR", "Only an orchestrator can be deleted with its workers", nil)
	}
	return rec, nil
}

// orchestratorWorkers are the sessions it opened: never another
// orchestrator's, nor a task opened by hand.
func (s *Service) orchestratorWorkers(ctx context.Context, orchestrator domain.SessionRecord) ([]domain.SessionRecord, error) {
	recs, err := s.store.ListSessions(ctx, orchestrator.ProjectID)
	if err != nil {
		return nil, toAPIError(err)
	}
	return slices.DeleteFunc(recs, func(rec domain.SessionRecord) bool {
		return rec.Kind != domain.KindWorker || rec.OrchestratorSessionID != orchestrator.ID
	}), nil
}
