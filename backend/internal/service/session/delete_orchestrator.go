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
	// BranchesKept, when set, receives the branches that could not be deleted.
	BranchesKept func([]domain.KeptBranch)
}

// branchDiscarder deletes the branches an orchestrator and its workers created.
// *pr.BranchDiscard implements it.
type branchDiscarder interface {
	PlanDiscard(ctx context.Context, orchestrator domain.SessionRecord, workers []domain.SessionRecord, merged []string) (domain.BranchDiscardPlan, error)
}

// sessionFolderCleaner removes a stopped session's folder ahead of its record,
// so that no branch of it is still checked out.
type sessionFolderCleaner interface {
	CleanupSession(ctx context.Context, id domain.SessionID) (string, error)
}

// Both are optional so focused fakes keep implementing the stable commander
// surface.
type sessionWorkInspector interface {
	InspectSessionWork(ctx context.Context, id domain.SessionID, merged []string) (sessionmanager.SessionWork, error)
}

// orchestratorHistory reads and deletes the chat an orchestrator shares with
// those it replaced. Optional, like the interfaces above.
type orchestratorHistory interface {
	OrchestratorPredecessors(ctx context.Context, id domain.SessionID) ([]domain.SessionID, error)
	OrchestratorSuccessor(ctx context.Context, id domain.SessionID) (domain.SessionID, bool, error)
	SharedSessionHistory(ctx context.Context, ids []domain.SessionID) (domain.SessionID, bool, error)
	DeleteOrchestratorConversation(ctx context.Context, id domain.SessionID, predecessors []domain.SessionID) error
	DetachRestoredOrchestrator(ctx context.Context, id domain.SessionID) error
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
	check, _, err := s.checkDeletion(ctx, id, queued)
	return check, err
}

// checkDeletion also returns the reading of the branches that the list came
// from, so that deleting takes nothing the list does not have.
func (s *Service) checkDeletion(ctx context.Context, id domain.SessionID, queued []QueuedTask) (DeletionCheck, domain.BranchDiscardPlan, error) {
	var plan domain.BranchDiscardPlan
	orchestrator, err := s.orchestratorRecord(ctx, id)
	if err != nil {
		return DeletionCheck{}, plan, err
	}
	predecessors, workers, err := s.orchestratorFamily(ctx, orchestrator)
	if err != nil {
		return DeletionCheck{}, plan, err
	}
	project, _, err := s.store.GetProject(ctx, string(orchestrator.ProjectID))
	if err != nil {
		return DeletionCheck{}, plan, toAPIError(err)
	}
	defaultBranch := strings.TrimPrefix(project.Config.WorktreeBaseBranch(), "origin/")

	check := DeletionCheck{Workers: len(workers), Pending: []DeletionItem{}}
	// The orchestrator, then everything that goes with it.
	others := append(slices.Clone(predecessors), workers...)
	family := append([]domain.SessionRecord{orchestrator}, others...)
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
	if s.branches != nil {
		if plan, err = s.branches.PlanDiscard(ctx, orchestrator, others, merged); err != nil {
			return DeletionCheck{}, plan, toAPIError(err)
		}
		check.Pending = addUnmergedBranches(check.Pending, family, plan.Unmerged)
	}
	for _, task := range queued {
		check.Pending = append(check.Pending, DeletionItem{
			Key: fmt.Sprintf("%s:%d", PendingQueued, task.ID), Cause: PendingQueued, Name: task.Label,
		})
	}
	return check, plan, nil
}

// addUnmergedBranches lists every branch the deletion would take unmerged work
// from, one row each: a row already there takes the commits it did not name
// into its key.
func addUnmergedBranches(items []DeletionItem, family []domain.SessionRecord, branches []domain.UnmergedBranch) []DeletionItem {
	for _, branch := range branches {
		detail := branch.Branch
		if branch.Repo != "" {
			detail = branch.Repo + "/" + detail
		}
		i := slices.IndexFunc(items, func(item DeletionItem) bool { return item.Cause == PendingUnmerged && item.Detail == detail })
		if i >= 0 {
			if !strings.Contains(items[i].Key, branch.HeadSHA) {
				items[i].Key += "," + branch.HeadSHA
			}
			continue
		}
		var owner domain.SessionRecord
		if j := slices.IndexFunc(family, func(rec domain.SessionRecord) bool { return rec.ID == branch.SessionID }); j >= 0 {
			owner = family[j]
		}
		items = append(items, deletionItem(owner, PendingUnmerged, detail, branch.HeadSHA))
	}
	return items
}

func deletionItem(rec domain.SessionRecord, cause, detail, version string) DeletionItem {
	name := rec.DisplayName
	if name == "" {
		name = string(rec.ID)
	}
	return DeletionItem{
		Key:   strings.Join([]string{cause, string(rec.ID), detail, version}, ":"),
		Cause: cause, SessionID: rec.ID, Name: name, Detail: detail,
	}
}

func (s *Service) pendingWork(ctx context.Context, rec domain.SessionRecord, prs []domain.PullRequest, unchecked bool, merged []string) []DeletionItem {
	var items []DeletionItem
	add := func(cause, detail, version string) {
		items = append(items, deletionItem(rec, cause, detail, version))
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

// launchKeeper records what an orchestrator's launched ideas produced while its
// records still exist.
type launchKeeper interface {
	KeepLaunchWork(ctx context.Context, orchestrator domain.SessionID) error
}

// SetLaunchKeeper supplies Planning's keeper. Call it before serving.
func (s *Service) SetLaunchKeeper(k launchKeeper) { s.launchKeeper = k }

// DeleteOrchestrator is the single place that deletes an orchestrator and all
// it owns: itself, its chat, the orchestrators it replaced in that chat, its
// workers and reviewers, everything they take up on this computer, and the
// branches they created, here and at the provider. It stops the orchestrator,
// cancels its queue, stops and deletes its workers, then the chat and the
// replaced orchestrators, and deletes it last, so that after a failure it
// remains, archived at worst, and the call can be repeated. A branch that cannot
// be deleted does not stop it. Pending work the person did not acknowledge, and
// history it may not delete, stop it before anything is lost.
func (s *Service) DeleteOrchestrator(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
	orchestrator, err := s.orchestratorRecord(ctx, id)
	if err != nil {
		return err
	}
	// The branches as the last confirmation read them: the only ones deleted.
	var branches domain.BranchDiscardPlan
	confirm := func(ctx context.Context) error {
		var queued []QueuedTask
		if opts.Queued != nil {
			if queued, err = opts.Queued(ctx); err != nil {
				return toAPIError(err)
			}
		}
		check, plan, err := s.checkDeletion(ctx, id, queued)
		if err != nil {
			return err
		}
		branches = plan
		if uncovered(check, opts.Acknowledged) {
			return errOrchestratorWorkChanged
		}
		return nil
	}
	if err := confirm(ctx); err != nil {
		return err
	}
	// Read before stopping, while it can still be told who was working.
	if err := s.keepLaunchWork(ctx, id); err != nil {
		return err
	}
	// It is not a replaced one, or it was refused above. One that was brought
	// back would look replaced again once stopped.
	if history, ok := s.store.(orchestratorHistory); ok {
		if err := history.DetachRestoredOrchestrator(ctx, id); err != nil {
			return toAPIError(err)
		}
	}
	if !orchestrator.IsTerminated {
		if _, err := s.kill(ctx, id, s.manager.Kill); err != nil {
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
	predecessors, workers, err := s.orchestratorFamily(ctx, orchestrator)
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
	// Purging deletes the pull request records.
	if err := s.keepLaunchWork(ctx, id); err != nil {
		return err
	}
	others := append(slices.Clone(predecessors), workers...)
	if err := s.discardBranches(ctx, orchestrator, others, branches, opts); err != nil {
		return err
	}
	for _, worker := range workers {
		if err := s.purgeSession(ctx, worker.ID, opts); err != nil {
			return incompleteDeletion(worker, err)
		}
	}
	// A spawn that was in flight when it was stopped.
	if _, left, err := s.orchestratorFamily(ctx, orchestrator); err != nil {
		return err
	} else if len(left) > 0 {
		return errOrchestratorWorkChanged
	}
	if err := s.deleteOrchestratorChat(ctx, orchestrator, predecessors, opts); err != nil {
		return err
	}
	// Nothing of it runs now, and its record still names its cache.
	s.reclaimBuildCache(ctx, id)
	if err := s.purgeSession(ctx, id, opts); err != nil {
		return incompleteDeletion(orchestrator, err)
	}
	return nil
}

func (s *Service) keepLaunchWork(ctx context.Context, orchestrator domain.SessionID) error {
	if s.launchKeeper == nil {
		return nil
	}
	if err := s.launchKeeper.KeepLaunchWork(ctx, orchestrator); err != nil {
		return fmt.Errorf("keep the launched ideas' pull requests: %w", err)
	}
	return nil
}

// discardBranches deletes their branches while the records that prove they are
// theirs still exist, so that a repeated call finds them again. Their folders
// go first: git keeps a branch a folder has checked out.
func (s *Service) discardBranches(ctx context.Context, orchestrator domain.SessionRecord, others []domain.SessionRecord, plan domain.BranchDiscardPlan, opts DeleteOrchestratorOptions) error {
	if plan.Run == nil {
		return nil
	}
	for _, rec := range append(slices.Clone(others), orchestrator) {
		if err := s.releaseSession(ctx, rec.ID, opts); err != nil {
			return incompleteDeletion(rec, err)
		}
		if cleaner, ok := s.manager.(sessionFolderCleaner); ok {
			// A folder that stays keeps its branch, which is then reported.
			if _, err := cleaner.CleanupSession(ctx, rec.ID); err != nil && s.logger != nil {
				s.logger.Warn("delete orchestrator: folder not released", "session", rec.ID, "err", err)
			}
		}
	}
	if kept := plan.Run(ctx); opts.BranchesKept != nil {
		opts.BranchesKept(kept)
	}
	return nil
}

// deleteOrchestratorChat releases what the orchestrator and those it replaced
// keep, deletes the chat they share and then the replaced ones. The order leaves
// a repeated call able to find whatever is left.
func (s *Service) deleteOrchestratorChat(ctx context.Context, orchestrator domain.SessionRecord, predecessors []domain.SessionRecord, opts DeleteOrchestratorOptions) error {
	history, ok := s.store.(orchestratorHistory)
	if !ok {
		return nil
	}
	ids := make([]domain.SessionID, 0, len(predecessors))
	for _, rec := range append(slices.Clone(predecessors), orchestrator) {
		if err := s.releaseSession(ctx, rec.ID, opts); err != nil {
			return incompleteDeletion(rec, err)
		}
		if rec.ID != orchestrator.ID {
			ids = append(ids, rec.ID)
		}
	}
	if err := history.DeleteOrchestratorConversation(ctx, orchestrator.ID, ids); err != nil {
		return incompleteDeletion(orchestrator, err)
	}
	for _, rec := range predecessors {
		if err := s.purgeSession(ctx, rec.ID, opts); err != nil {
			return incompleteDeletion(rec, err)
		}
	}
	return nil
}

// releaseSession removes what AO keeps for a stopped session. It is forced,
// losing uncommitted changes, only when the person accepted losing that
// session's work.
func (s *Service) releaseSession(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
	releaser, ok := s.manager.(sessionReleaser)
	if !ok {
		return nil
	}
	force := slices.ContainsFunc(opts.Acknowledged, func(key string) bool {
		parts := strings.SplitN(key, ":", 3)
		return len(parts) > 1 && parts[1] == string(id) &&
			slices.Contains([]string{PendingDirty, PendingWorking, PendingWaiting, PendingUnchecked}, parts[0])
	})
	if err := releaser.ReleaseSessionForDelete(ctx, id, force); err != nil {
		return toAPIError(err)
	}
	return nil
}

// purgeSession deletes one stopped session and what it takes up on disk.
func (s *Service) purgeSession(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
	if err := s.releaseSession(ctx, id, opts); err != nil {
		return err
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

// orchestratorFamily is what goes with an orchestrator: those it replaced in its
// chat, and the workers it or they opened, never another orchestrator's nor a
// task opened by hand. It refuses one whose chat another orchestrator now holds,
// and history that would outlive the deletion, so that nothing is stopped or
// deleted unless all of it can be.
func (s *Service) orchestratorFamily(ctx context.Context, orchestrator domain.SessionRecord) (predecessors, workers []domain.SessionRecord, err error) {
	recs, err := s.store.ListSessions(ctx, orchestrator.ProjectID)
	if err != nil {
		return nil, nil, toAPIError(err)
	}
	history, ok := s.store.(orchestratorHistory)
	var replaced []domain.SessionID
	if ok {
		successor, found, err := history.OrchestratorSuccessor(ctx, orchestrator.ID)
		if err != nil {
			return nil, nil, toAPIError(err)
		}
		if found {
			return nil, nil, errOrchestratorReplaced(recs, successor)
		}
		if replaced, err = history.OrchestratorPredecessors(ctx, orchestrator.ID); err != nil {
			return nil, nil, toAPIError(err)
		}
	}
	ids := []domain.SessionID{orchestrator.ID}
	for _, rec := range recs {
		switch {
		case slices.Contains(replaced, rec.ID):
			predecessors = append(predecessors, rec)
		case rec.Kind == domain.KindWorker && (rec.OrchestratorSessionID == orchestrator.ID || slices.Contains(replaced, rec.OrchestratorSessionID)):
			workers = append(workers, rec)
		default:
			continue
		}
		ids = append(ids, rec.ID)
	}
	if ok {
		shared, found, err := history.SharedSessionHistory(ctx, ids)
		if err != nil {
			return nil, nil, toAPIError(err)
		}
		if found {
			return nil, nil, apierr.Conflict("SESSION_HISTORY_SHARED", fmt.Sprintf(
				"%s has turns in a conversation that outlives it, so nothing was deleted.", sessionName(recs, shared)), nil)
		}
	}
	return predecessors, workers, nil
}

func errOrchestratorReplaced(recs []domain.SessionRecord, successor domain.SessionID) error {
	name := sessionName(recs, successor)
	return apierr.Conflict("ORCHESTRATOR_REPLACED", fmt.Sprintf(
		"This orchestrator was replaced and %s continues its conversation, so nothing was deleted. Delete %s to delete both.", name, name),
		map[string]any{"successorId": string(successor), "successorName": name})
}

func sessionName(recs []domain.SessionRecord, id domain.SessionID) string {
	if i := slices.IndexFunc(recs, func(rec domain.SessionRecord) bool { return rec.ID == id }); i >= 0 && recs[i].DisplayName != "" {
		return recs[i].DisplayName
	}
	return string(id)
}
