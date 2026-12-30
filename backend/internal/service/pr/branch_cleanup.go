package pr

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// BranchCleanupStore is what the branch cleanup reads and remembers.
type BranchCleanupStore interface {
	ListProjects(ctx context.Context) ([]domain.ProjectRecord, error)
	ListAllSessions(ctx context.Context) ([]domain.SessionRecord, error)
	GetSession(ctx context.Context, id domain.SessionID) (domain.SessionRecord, bool, error)
	ListPRsBySession(ctx context.Context, id domain.SessionID) ([]domain.PullRequest, error)
	ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)
	ListReportedPRURLs(ctx context.Context, id domain.SessionID) ([]string, error)
	GetSessionCreatedBranch(ctx context.Context, id domain.SessionID) (string, error)
	GetBranchCleanup(ctx context.Context, prURL string) (done, notified bool, notice string, err error)
	SaveBranchCleanupNotice(ctx context.Context, prURL, notice string, at time.Time) error
	SaveBranchCleanup(ctx context.Context, prURL string, done, notified bool, at time.Time) error
}

// BranchCleanupSessions closes finished workers and reclaims their folders.
type BranchCleanupSessions interface {
	Kill(ctx context.Context, id domain.SessionID) (bool, error)
	CleanupSession(ctx context.Context, id domain.SessionID) (string, error)
}

// BuildCaches frees the build cache of an orchestrator whose work was merged.
// It waits by itself for whoever of it is still working, and a failure to
// remove never holds back the branches.
type BuildCaches interface {
	ReclaimBuildCache(ctx context.Context, orchestrator domain.SessionID)
	SweepBuildCaches(ctx context.Context)
}

// BranchCleanup deletes, once a pull request reached the default branch, the
// branches of that work: the issue branch and its plan's workers for a final
// PR, or the one worker's branches for a direct PR. Anything it cannot prove
// merged and unused stays.
type BranchCleanup struct {
	Store         BranchCleanupStore
	SCM           ports.SCMBranchCleaner
	Git           ports.MergedBranchWorkspace
	Sessions      BranchCleanupSessions
	Messenger     ports.AgentMessenger
	DefaultBranch func(context.Context, domain.ProjectRecord) (string, error)
	// SessionBranch is the branch this installation generates for a worker.
	// Another installation sharing a clone generates a different one.
	SessionBranch func(domain.SessionID) string
	Logger        *slog.Logger
	// BuildCaches is optional.
	BuildCaches BuildCaches
	// reclaimed holds the pull requests whose cache was already asked for, so a
	// job that keeps waiting does not clear it again on every pass.
	reclaimed map[string]bool
}

// Start runs the cleanup every interval until ctx ends. Each pass reads what is
// left to do from the store, so a failure or a restart only delays it.
func (c *BranchCleanup) Start(ctx context.Context, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.Run(ctx)
			}
		}
	}()
	return done
}

// cleanupJob is one merged pull request and the work it made redundant.
type cleanupJob struct {
	project       domain.ProjectRecord
	pr            domain.PullRequest
	defaultBranch string
	issueBranch   string // "" for a direct PR
	direct        bool
	workers       []domain.SessionRecord
	orchestrator  domain.SessionID // the one to tell, "" when none is live
	cacheOwner    domain.SessionID // the one whose work this is, "" when none
	notice        string           // the text already composed for it, if any
}

// cleanupState is what one project's pass works from.
type cleanupState struct {
	project  domain.ProjectRecord
	sessions map[domain.SessionID]domain.SessionRecord
	prs      map[domain.SessionID][]domain.PullRequest
	plans    []domain.WorkflowPlan
}

// Run makes one pass over every merged pull request still to be cleaned up.
func (c *BranchCleanup) Run(ctx context.Context) {
	if err := c.run(ctx); err != nil && ctx.Err() == nil {
		c.Logger.Warn("branch cleanup: read failed", "err", err)
	}
	if c.BuildCaches != nil {
		c.BuildCaches.SweepBuildCaches(ctx)
	}
}

func (c *BranchCleanup) run(ctx context.Context) error {
	projects, err := c.Store.ListProjects(ctx)
	if err != nil {
		return err
	}
	sessions, err := c.Store.ListAllSessions(ctx)
	if err != nil {
		return err
	}
	for _, project := range projects {
		// A workspace project spreads one branch name over several
		// repositories, which this cleanup does not handle.
		if !project.ArchivedAt.IsZero() || project.Kind.WithDefault() != domain.ProjectKindSingleRepo {
			continue
		}
		state := cleanupState{project: project, sessions: map[domain.SessionID]domain.SessionRecord{}, prs: map[domain.SessionID][]domain.PullRequest{}}
		for _, s := range sessions {
			if s.ProjectID != domain.ProjectID(project.ID) {
				continue
			}
			state.sessions[s.ID] = s
			if state.prs[s.ID], err = c.Store.ListPRsBySession(ctx, s.ID); err != nil {
				return err
			}
		}
		if state.plans, err = c.Store.ListWorkflowPlans(ctx, domain.ProjectID(project.ID)); err != nil {
			return err
		}
		if err := c.runProject(ctx, state); err != nil {
			return err
		}
	}
	return nil
}

func (c *BranchCleanup) runProject(ctx context.Context, state cleanupState) error {
	defaultBranch := ""
	for _, id := range slices.Sorted(maps.Keys(state.prs)) {
		for _, pr := range state.prs[id] {
			if !pr.Merged || pr.Provider != "github" || pr.HeadFromFork {
				continue
			}
			done, notified, notice, err := c.Store.GetBranchCleanup(ctx, pr.URL)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			if defaultBranch == "" {
				if defaultBranch, err = c.DefaultBranch(ctx, state.project); err != nil || defaultBranch == "" {
					c.Logger.Warn("branch cleanup: default branch unknown", "project", state.project.ID, "err", err)
					return nil
				}
			}
			if pr.TargetBranch != defaultBranch {
				continue
			}
			job, ok := state.job(id, pr)
			if !ok {
				continue
			}
			job.defaultBranch, job.notice = defaultBranch, notice
			done, notified, err = c.clean(ctx, state, job, notified)
			if err != nil {
				c.Logger.Warn("branch cleanup: will retry", "pr", pr.URL, "err", err)
			} else {
				c.reclaimBuildCache(ctx, job)
			}
			// A notice already sent is remembered even when the pass failed.
			if err := c.Store.SaveBranchCleanup(ctx, pr.URL, done, notified, time.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *BranchCleanup) reclaimBuildCache(ctx context.Context, job cleanupJob) {
	if c.BuildCaches == nil || job.cacheOwner == "" || c.reclaimed[job.pr.URL] {
		return
	}
	if c.reclaimed == nil {
		c.reclaimed = map[string]bool{}
	}
	c.reclaimed[job.pr.URL] = true
	c.BuildCaches.ReclaimBuildCache(ctx, job.cacheOwner)
}

// job says what a merged pull request made redundant. ok is false when it is
// neither a plan's final PR nor the direct PR of a lone worker.
func (s cleanupState) job(owner domain.SessionID, pr domain.PullRequest) (cleanupJob, bool) {
	job := cleanupJob{project: s.project, pr: pr}
	isFinal, inPlan := false, false
	for _, plan := range s.plans {
		// Only a recorded URL says so: a later plan can reuse a branch name.
		final := plan.FinalPRURL != "" && (plan.FinalPRURL == pr.URL || plan.FinalPRURL == pr.HTMLURL)
		for _, node := range plan.Nodes {
			worker, ok := s.sessions[node.WorkerSessionID]
			if !ok {
				continue
			}
			inPlan = inPlan || worker.ID == owner
			if final && worker.Kind == domain.KindWorker && !slices.ContainsFunc(job.workers, func(w domain.SessionRecord) bool { return w.ID == worker.ID }) {
				job.workers = append(job.workers, worker)
			}
		}
		if final && !isFinal {
			isFinal = true
			job.issueBranch = plan.IssueBranch
			job.orchestrator = s.liveOrchestrator(plan.OrchestratorSessionID)
			job.cacheOwner = plan.OrchestratorSessionID
		}
	}
	if isFinal {
		return job, true
	}
	rec := s.sessions[owner]
	// A plan worker waits for the final PR.
	if rec.Kind != domain.KindWorker || inPlan {
		return job, false
	}
	job.direct = true
	job.workers = []domain.SessionRecord{rec}
	job.orchestrator = s.liveOrchestrator(rec.OrchestratorSessionID)
	job.cacheOwner = rec.OrchestratorSessionID
	return job, true
}

// liveOrchestrator is preferred when it is still open, else the newest open
// orchestrator of the project.
func (s cleanupState) liveOrchestrator(preferred domain.SessionID) domain.SessionID {
	if rec, ok := s.sessions[preferred]; ok && !rec.IsTerminated {
		return preferred
	}
	var newest domain.SessionRecord
	for _, rec := range s.sessions {
		if rec.Kind == domain.KindOrchestrator && !rec.IsTerminated && (newest.ID == "" || rec.CreatedAt.After(newest.CreatedAt)) {
			newest = rec
		}
	}
	return newest.ID
}

// clean runs one job. It returns whether nothing is left to do and whether the
// orchestrator has been told; an error means something could not be checked.
func (c *BranchCleanup) clean(ctx context.Context, state cleanupState, job cleanupJob, notified bool) (bool, bool, error) {
	owner, name, ok := strings.Cut(job.pr.Repo, "/")
	if !ok {
		return false, notified, fmt.Errorf("repository %q has no owner", job.pr.Repo)
	}
	repo := ports.SCMRepo{Provider: job.pr.Provider, Host: job.pr.Host, Owner: owner, Name: name, Repo: job.pr.Repo}
	merged, err := c.SCM.MergedPR(ctx, ports.SCMPRRef{Repo: repo, Number: job.pr.Number, URL: job.pr.URL})
	if err != nil {
		return false, notified, err
	}
	if !merged.Merged || merged.BaseBranch != job.defaultBranch {
		return false, notified, fmt.Errorf("the provider does not report it merged into %s", job.defaultBranch)
	}
	path := job.project.Path
	if err := c.Git.FetchMergedHead(ctx, path, job.pr.Number, merged.HeadSHA); err != nil {
		return false, notified, err
	}
	local, err := c.Git.LocalBranches(ctx, path)
	if err != nil {
		return false, notified, err
	}

	var waiting, kept []string
	heads, err := c.branchHeads(ctx, state, job, repo)
	if err != nil {
		return false, notified, err
	}
	// copies are local branches only; the provider is not asked to delete them.
	owned, held, copies := map[string]bool{}, map[string]bool{}, map[string]string{}
	if job.issueBranch != "" {
		owned[job.issueBranch] = true
	}
	unproven := map[string]domain.SessionID{}
	for _, worker := range job.workers {
		reported, err := c.Store.ListReportedPRURLs(ctx, worker.ID)
		if err != nil {
			return false, notified, err
		}
		branches, others := state.workerBranches(worker, job, c.SessionBranch(worker.ID), local, reported)
		for _, branch := range others {
			unproven[branch] = worker.ID
		}
		// A worker that only looked at the merged pull request is left alone.
		if job.direct && !slices.Contains(branches, job.pr.SourceBranch) {
			continue
		}
		reason, err := c.closeWorker(ctx, state, worker, merged.HeadSHA)
		if err != nil {
			return false, notified, err
		}
		if reason != "" {
			waiting = append(waiting, fmt.Sprintf("session %s: %s", worker.ID, reason))
			// Its folder's branch is only held back, never deleted on that alone.
			held[worker.Metadata.Branch] = true
			for _, branch := range branches {
				held[branch] = true
			}
			continue
		}
		for _, branch := range branches {
			owned[branch] = true
		}
		created, err := c.Store.GetSessionCreatedBranch(ctx, worker.ID)
		if err != nil {
			return false, notified, err
		}
		// A local branch under another name is the worker's copy only when its
		// session created it, still records it and it follows a branch of that same worker or, for a
		// plan's worker spawned on an existing base, the issue branch.
		copied := worker.Metadata.Branch
		follows := slices.Contains(branches, local[copied]) || job.issueBranch != "" && local[copied] == job.issueBranch
		if copied == created && follows && !slices.Contains(branches, copied) {
			copies[copied] = local[copied]
		}
	}
	for branch, upstream := range copies {
		if !owned[branch] {
			owned[branch] = true
			// Work that follows the issue branch has to be in the final PR.
			if head, ok := heads[upstream]; ok && upstream != job.issueBranch {
				heads[branch] = head
			}
		} else {
			delete(copies, branch)
		}
	}
	protected, inUse := state.protectedBranches(job)
	for _, branch := range slices.Sorted(maps.Keys(unproven)) {
		if _, used := inUse[branch]; !used && !owned[branch] && !held[branch] && !protected[branch] {
			kept = append(kept, fmt.Sprintf("%s: nothing shows that session %s created it", branch, unproven[branch]))
		}
	}

	for _, branch := range slices.Sorted(maps.Keys(owned)) {
		if held[branch] || protected[branch] {
			continue
		}
		if id, ok := inUse[branch]; ok {
			waiting = append(waiting, fmt.Sprintf("%s: session %s is using it", branch, id))
			continue
		}
		head, ok := heads[branch]
		if !ok {
			head = merged.HeadSHA
		}
		var reason string
		if _, localOnly := copies[branch]; localOnly {
			reason, err = c.Git.DeleteMergedBranch(ctx, path, branch, head)
		} else {
			reason, err = c.deleteBranch(ctx, repo, path, branch, head, local)
		}
		if errors.Is(err, ports.ErrWorkspaceBranchCheckedOutElsewhere) {
			waiting = append(waiting, fmt.Sprintf("%s: %v", branch, err))
			continue
		}
		if err != nil {
			return false, notified, err
		}
		if reason != "" {
			kept = append(kept, branch+": "+reason)
		}
	}

	notes := slices.Concat(waiting, kept)
	if len(notes) > 0 && !notified && job.orchestrator != "" {
		// A Chat takes one client message id once, and only with the same
		// text, so the text is saved before it is first sent.
		if job.notice == "" {
			job.notice = fmt.Sprintf(
				"Delegient cleaned up branches after %s was merged, and left these alone:\n- %s\nTell the person. Do not delete them yourself.",
				job.pr.URL, strings.Join(notes, "\n- "))
			if err := c.Store.SaveBranchCleanupNotice(ctx, job.pr.URL, job.notice, time.Now()); err != nil {
				return false, false, err
			}
		}
		if err := c.Messenger.Send(ports.WithClientMessageID(ctx, noticeID(job.pr.URL)), job.orchestrator, job.notice); err != nil {
			return false, false, err
		}
		notified = true
	}
	return len(waiting) == 0 && (len(notes) == 0 || notified), notified, nil
}

// noticeID names the delivery of one pull request's notice. A terminal accepts
// only letters, digits, ':', '-' and '_' in it, so the URL is hashed.
func noticeID(prURL string) string {
	return fmt.Sprintf("branch-cleanup:%x", sha256.Sum256([]byte(prURL)))
}

// branchHeads maps a branch a worker merged into the default branch through
// another pull request to the last commit of that one, the latest if several.
// Every other branch is compared with the job's own pull request.
func (c *BranchCleanup) branchHeads(ctx context.Context, state cleanupState, job cleanupJob, repo ports.SCMRepo) (map[string]string, error) {
	latest := map[string]domain.PullRequest{}
	for _, worker := range job.workers {
		for _, pr := range state.prs[worker.ID] {
			if pr.Merged && pr.TargetBranch == job.defaultBranch && pr.Repo == job.pr.Repo && !pr.HeadFromFork &&
				pr.Number > latest[pr.SourceBranch].Number {
				latest[pr.SourceBranch] = pr
			}
		}
	}
	heads := map[string]string{}
	for branch, pr := range latest {
		if pr.Number == job.pr.Number {
			continue
		}
		merged, err := c.SCM.MergedPR(ctx, ports.SCMPRRef{Repo: repo, Number: pr.Number, URL: pr.URL})
		if err != nil {
			return nil, err
		}
		if !merged.Merged || merged.BaseBranch != job.defaultBranch {
			continue
		}
		if err := c.Git.FetchMergedHead(ctx, job.project.Path, pr.Number, merged.HeadSHA); err != nil {
			return nil, err
		}
		heads[branch] = merged.HeadSHA
	}
	return heads, nil
}

// deleteBranch removes one branch from the provider and the repository. A
// branch that must stay on either side stays on both.
func (c *BranchCleanup) deleteBranch(ctx context.Context, repo ports.SCMRepo, path, branch, head string, local map[string]string) (string, error) {
	_, isLocal := local[branch]
	if isLocal {
		if kept, err := c.Git.CheckMergedBranch(ctx, path, branch, head); err != nil || kept != "" {
			return kept, err
		}
	}
	if kept, err := c.SCM.DeleteMergedBranch(ctx, repo, branch, head); err != nil || kept != "" || !isLocal {
		return kept, err
	}
	return c.Git.DeleteMergedBranch(ctx, path, branch, head)
}

// closeWorker closes a finished worker and removes its folder. It returns why
// the worker must be left as it is.
func (c *BranchCleanup) closeWorker(ctx context.Context, state cleanupState, worker domain.SessionRecord, head string) (string, error) {
	if !worker.IsTerminated {
		if reason := stayReason(worker, state.prs[worker.ID]); reason != "" {
			return reason, nil
		}
	}
	if path := worker.Metadata.WorkspacePath; path != "" {
		if reason, err := c.Git.UnsavedWork(ctx, path, head); err != nil || reason != "" {
			return reason, err
		}
	}
	if !worker.IsTerminated {
		// The pass read the session before its calls to the provider, and the
		// worker may have started again since.
		current, ok, err := c.Store.GetSession(ctx, worker.ID)
		if err != nil {
			return "", err
		}
		if ok && !current.IsTerminated {
			prs, err := c.Store.ListPRsBySession(ctx, worker.ID)
			if err != nil {
				return "", err
			}
			if reason := stayReason(current, prs); reason != "" {
				return reason, nil
			}
			if _, err := c.Sessions.Kill(ctx, worker.ID); err != nil {
				return "", err
			}
		}
	}
	return c.Sessions.CleanupSession(ctx, worker.ID)
}

// stayReason says why an open worker must not be closed.
func stayReason(worker domain.SessionRecord, prs []domain.PullRequest) string {
	switch {
	case worker.Activity.State != domain.ActivityIdle && worker.Activity.State != domain.ActivityExited,
		worker.WaitingOnBackgroundTask(time.Now()):
		return "it is still working or waiting for an answer"
	case slices.ContainsFunc(prs, func(pr domain.PullRequest) bool { return !pr.Merged && !pr.Closed }):
		return "it still has an open pull request"
	case !worker.TerminateOnPRMerge:
		return "it is set to stay open after a merge"
	}
	return ""
}

// workerBranches splits the branches of a worker into the ones something shows
// it created and the sources of its other pull requests. A claim associates
// anyone's pull request with a session, and the branch recorded for a session
// is whatever its folder has checked out, so neither proves anything, and nor do
// a pull request's target or date. A branch is the worker's when it is named
// after the session or the session reported creating its pull request.
func (s cleanupState) workerBranches(worker domain.SessionRecord, job cleanupJob, generated string, local map[string]string, reported []string) (own, others []string) {
	for branch := range local {
		if namedAfter(branch, generated) {
			own = append(own, branch)
		}
	}
	for _, pr := range s.prs[worker.ID] {
		if pr.Repo != job.pr.Repo || pr.HeadFromFork || pr.SourceBranch == "" {
			continue
		}
		if namedAfter(pr.SourceBranch, generated) || slices.Contains(reported, pr.URL) ||
			pr.HTMLURL != "" && slices.Contains(reported, pr.HTMLURL) {
			own = append(own, pr.SourceBranch)
		} else {
			others = append(others, pr.SourceBranch)
		}
	}
	return own, others
}

// namedAfter reports whether branch is in the namespace of a session's
// generated branch, orchestrator/[data dir/]<id>/root, or its older ao/ form.
// Another data dir's sessions share the ids but not the namespace.
func namedAfter(branch, generated string) bool {
	namespace := strings.TrimSuffix(generated, "/root")
	legacy := domain.LegacySessionBranchPrefix + strings.TrimPrefix(namespace, domain.SessionBranchPrefix)
	for _, prefix := range []string{namespace, legacy} {
		if branch == prefix || strings.HasPrefix(branch, prefix+"/") {
			return true
		}
	}
	return false
}

// protectedBranches are never deleted: the default branch and the
// orchestrators' own. inUse are the ones another open session is on, which
// wait until it leaves them.
func (s cleanupState) protectedBranches(job cleanupJob) (protected map[string]bool, inUse map[string]domain.SessionID) {
	protected, inUse = map[string]bool{job.defaultBranch: true}, map[string]domain.SessionID{}
	for _, rec := range s.sessions {
		branch := rec.Metadata.Branch
		generated := strings.HasPrefix(branch, domain.SessionBranchPrefix+"/") || strings.HasPrefix(branch, domain.LegacySessionBranchPrefix+"/")
		switch {
		case rec.Kind == domain.KindOrchestrator && branch == job.issueBranch:
			// An orchestrator may have the issue branch checked out; that
			// does not make it its own.
		case rec.Kind == domain.KindOrchestrator && (generated || rec.IsTerminated):
			protected[branch] = true
		case !rec.IsTerminated && !slices.ContainsFunc(job.workers, func(w domain.SessionRecord) bool { return w.ID == rec.ID }):
			inUse[branch] = rec.ID
		}
	}
	return protected, inUse
}
