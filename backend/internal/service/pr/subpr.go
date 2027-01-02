package pr

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// CallerResolver says whether a calling session is an orchestrator, and for
// which project.
type CallerResolver interface {
	OrchestratorProject(ctx context.Context, sessionID string) (projectID string, ok bool, err error)
	// PROwnerOrchestrator names the live orchestrator whose work the PR is,
	// empty when no live one owns it.
	PROwnerOrchestrator(ctx context.Context, prURL string) (sessionID string, err error)
}

// SubPRProject is what the orchestrator guards need to know about the project
// that owns a PR.
type SubPRProject struct {
	ProjectID string
	// DefaultBranch is the resolved git default, never "auto". Empty means it
	// could not be resolved, which the guards treat as forbidden.
	DefaultBranch string
	// AutoMerge is whether the project lets an orchestrator merge sub-PRs.
	AutoMerge bool
	// AutoIntegrate is whether the project lets Delegient itself merge its
	// finished work into the default branch.
	AutoIntegrate bool
	// HasRepo is whether the project has a GitHub (or other SCM) remote.
	HasRepo bool
	// IssuePart is true when the PR targets the issue branch of an active
	// workflow plan. Only then does it merge without an approval.
	IssuePart bool
}

// ProjectLookup finds the project that owns a tracked PR.
type ProjectLookup interface {
	ProjectForPR(ctx context.Context, prURL string) (SubPRProject, error)
}

// ReviewVerdictReader reads AO's review verdicts.
type ReviewVerdictReader interface {
	// ReviewStanding reads what AO's review passes say about the PR at headSHA.
	ReviewStanding(ctx context.Context, sessionID domain.SessionID, prURL, headSHA string) (domain.ReviewStanding, error)
}

// openSubPRLister lists the open PRs that target a branch. The store provides
// it; SyncBranch needs it to refuse while sub-PRs are waiting to merge.
type openSubPRLister interface {
	ListOpenPRsTargeting(ctx context.Context, branch string) ([]domain.PullRequest, error)
}

// SubPRMergeRequest identifies a sub-PR and pins the merge to its head.
type SubPRMergeRequest struct {
	PRID, PRURL, ExpectedHeadSHA string
}

// SyncBranchRequest identifies the final PR whose branch is synced with the
// default branch, pinned to its head.
type SyncBranchRequest struct {
	PRID, PRURL, ExpectedHeadSHA string
}

// orchestratorCaller resolves the calling session to an orchestrator. ok is
// false for the desktop, workers and anything else; an unresolvable caller
// fails closed.
func (s *ActionService) orchestratorCaller(ctx context.Context) (projectID string, ok bool, err error) {
	session := caller.From(ctx)
	if session == "" || s.callers == nil {
		return "", false, nil
	}
	projectID, ok, err = s.callers.OrchestratorProject(ctx, session)
	if err != nil {
		return "", false, fmt.Errorf("resolve calling session: %w", err)
	}
	return projectID, ok, nil
}

// guardPROwner refuses an orchestrator acting on another live orchestrator's
// PR. A PR with no live owner stays open to any orchestrator of its project.
func (s *ActionService) guardPROwner(ctx context.Context, prURL string) error {
	owner, err := s.callers.PROwnerOrchestrator(ctx, prURL)
	if err != nil {
		return fmt.Errorf("resolve pull request owner: %w", err)
	}
	if owner != "" && owner != caller.From(ctx) {
		return fmt.Errorf("%w: it belongs to orchestrator %s", ErrSubPRNotOwner, owner)
	}
	return nil
}

// guardOrchestratorTarget refuses an orchestrator caller whose merge would land
// in the project's default branch or that is another orchestrator's PR. Humans and workers are never limited here.
// An orchestrator whose project or default branch cannot be resolved is refused
// too, so the guard fails closed.
func (s *ActionService) guardOrchestratorTarget(ctx context.Context, prURL, targetBranch string) error {
	_, isOrchestrator, err := s.orchestratorCaller(ctx)
	if err != nil {
		return err
	}
	if !isOrchestrator {
		return nil
	}
	if s.projects == nil {
		return fmt.Errorf("%w: project lookup is not configured", ErrPRDefaultBranchForbidden)
	}
	project, err := s.projects.ProjectForPR(ctx, prURL)
	if err != nil {
		return fmt.Errorf("%w: resolve project default branch: %w", ErrPRDefaultBranchForbidden, err)
	}
	if err := checkNotDefaultBranch(project, targetBranch); err != nil {
		return err
	}
	return s.guardPROwner(ctx, prURL)
}

// IsIssueBranchPR reports whether pr is a sub-PR into an orchestrator issue
// branch: its target is not the project's default branch and neither is its
// source. It is the same structural test MergeSubPR enforces. An unknown
// default branch or target never qualifies, so the answer fails closed.
func IsIssueBranchPR(pr domain.PullRequest, defaultBranch string) bool {
	if checkNotDefaultBranch(SubPRProject{DefaultBranch: defaultBranch}, pr.TargetBranch) != nil {
		return false
	}
	return !headIsDefaultBranch(pr, defaultBranch)
}

func headIsDefaultBranch(pr domain.PullRequest, defaultBranch string) bool {
	return pr.HeadIsDefaultBranch || strings.TrimSpace(pr.SourceBranch) == strings.TrimSpace(defaultBranch)
}

func checkNotDefaultBranch(project SubPRProject, targetBranch string) error {
	def := strings.TrimSpace(project.DefaultBranch)
	target := strings.TrimSpace(targetBranch)
	if def == "" || target == "" || target == def {
		return ErrPRDefaultBranchForbidden
	}
	return nil
}

// MergeSubPR merges a worker's sub-PR into its issue branch with a merge
// commit. It is the only way an orchestrator integrates a PR, and it refuses
// unless every condition holds: the caller is the orchestrator of the PR's
// project, the project allows automatic sub-PR merges, the target is not the
// default branch, CI ran and passed at the exact head, no AO review of the PR
// is running or asked for changes on that head, and the PR has no conflicts. A
// part of a workflow plan needs no review of its own, since the issue's final
// PR is reviewed once; any other sub-PR also needs an approval. When no check
// ran at all, the person must merge it (ErrSubPRNoChecks).
func (s *ActionService) MergeSubPR(ctx context.Context, request SubPRMergeRequest) (MergeResult, error) {
	if err := s.subPRConfigured(request); err != nil {
		return MergeResult{}, err
	}
	if s.callers == nil {
		return MergeResult{}, errors.New("pr: sub-PR merge is not configured")
	}
	callerProject, isOrchestrator, err := s.orchestratorCaller(ctx)
	if err != nil {
		return MergeResult{}, err
	}
	if !isOrchestrator {
		return MergeResult{}, ErrSubPRNotOrchestrator
	}
	return s.mergeSubPR(ctx, request, func(tracked domain.PullRequest, project SubPRProject) error {
		if project.ProjectID != callerProject {
			return ErrSubPRNotOrchestrator
		}
		return s.guardPROwner(ctx, tracked.URL)
	})
}

// MergeIssuePart is MergeSubPR for the daemon's own work flow: the same
// conditions, with no calling agent. It is never exposed over HTTP.
func (s *ActionService) MergeIssuePart(ctx context.Context, request SubPRMergeRequest) (MergeResult, error) {
	if err := s.subPRConfigured(request); err != nil {
		return MergeResult{}, err
	}
	return s.mergeSubPR(ctx, request, func(domain.PullRequest, SubPRProject) error { return nil })
}

func (s *ActionService) subPRConfigured(request SubPRMergeRequest) error {
	if _, err := parsePRNumber(request.PRID); err != nil || strings.TrimSpace(request.PRURL) == "" {
		return fmt.Errorf("%w: invalid pull request identity", ErrInvalidPR)
	}
	if s.store == nil || s.merger == nil || s.reader == nil || s.projects == nil || s.verdicts == nil {
		return errors.New("pr: sub-PR merge is not configured")
	}
	if !gitSHAPattern.MatchString(strings.ToLower(strings.TrimSpace(request.ExpectedHeadSHA))) {
		return fmt.Errorf("%w: invalid expected head", ErrInvalidPR)
	}
	return nil
}

func (s *ActionService) mergeSubPR(ctx context.Context, request SubPRMergeRequest, authorize func(domain.PullRequest, SubPRProject) error) (MergeResult, error) {
	prNumber, err := parsePRNumber(request.PRID)
	if err != nil {
		return MergeResult{}, fmt.Errorf("%w: invalid pull request identity", ErrInvalidPR)
	}
	expectedHead := strings.ToLower(strings.TrimSpace(request.ExpectedHeadSHA))
	tracked, ok, err := s.store.GetPR(ctx, request.PRURL)
	if err != nil {
		return MergeResult{}, fmt.Errorf("load pull request: %w", err)
	}
	if !ok || tracked.Number != prNumber {
		return MergeResult{}, ErrPRNotFound
	}
	if tracked.Draft || tracked.Merged || tracked.Closed {
		return MergeResult{}, ErrPRNotMergeable
	}
	project, err := s.projects.ProjectForPR(ctx, tracked.URL)
	if err != nil {
		return MergeResult{}, fmt.Errorf("%w: resolve project default branch: %w", ErrPRDefaultBranchForbidden, err)
	}
	if err := authorize(tracked, project); err != nil {
		return MergeResult{}, err
	}
	if !project.HasRepo {
		return MergeResult{}, fmt.Errorf("%w: the project has no GitHub remote", ErrPRPreconditions)
	}
	if !project.AutoMerge {
		return MergeResult{}, ErrSubPRAutoMergeOff
	}
	if err := checkNotDefaultBranch(project, tracked.TargetBranch); err != nil {
		return MergeResult{}, err
	}
	if headIsDefaultBranch(tracked, project.DefaultBranch) {
		return MergeResult{}, ErrSubPRBaseNotIssueBranch
	}
	if !gitSHAPattern.MatchString(strings.TrimSpace(tracked.HeadSHA)) {
		return MergeResult{}, fmt.Errorf("%w: pull request head is unknown", ErrPRPreconditions)
	}
	if !strings.EqualFold(expectedHead, tracked.HeadSHA) {
		return MergeResult{}, ErrPRHeadChanged
	}
	repo, ok := scmRepoForPR(tracked)
	if !ok {
		return MergeResult{}, fmt.Errorf("%w: pull request repository is unknown", ErrPRPreconditions)
	}
	ref := ports.SCMPRRef{Repo: repo, Number: tracked.Number, URL: tracked.URL}

	fresh, review, err := s.fetchMergeReadiness(ctx, ref)
	if err != nil {
		return MergeResult{}, err
	}
	if !strings.EqualFold(fresh.PR.HeadSHA, expectedHead) {
		return MergeResult{}, ErrPRHeadChanged
	}
	// A retarget keeps the head, and the provider merges into whatever the base
	// is now: it must still be the recorded issue branch.
	if err := checkNotDefaultBranch(project, fresh.PR.TargetBranch); err != nil {
		return MergeResult{}, err
	}
	if strings.TrimSpace(fresh.PR.TargetBranch) != strings.TrimSpace(tracked.TargetBranch) {
		return MergeResult{}, ErrSubPRNotReady
	}
	// The same goes for the head branch the provider reports now.
	source := strings.TrimSpace(fresh.PR.SourceBranch)
	if source == "" || fresh.PR.HeadIsDefaultBranch || source == strings.TrimSpace(project.DefaultBranch) {
		return MergeResult{}, ErrSubPRBaseNotIssueBranch
	}
	if source != strings.TrimSpace(tracked.SourceBranch) {
		return MergeResult{}, ErrSubPRNotReady
	}
	if hasNoChecks(fresh.CI) {
		if s.noChecksSettled(ctx, repo, fresh) {
			return MergeResult{}, ErrSubPRNoChecks
		}
		return MergeResult{}, ErrSubPRNotReady
	}
	// Strict readiness: CI must have passed (no "no checks" allowance),
	// mergeable, and no unresolved human comments.
	if fresh.PR.MergeQueue != nil || fresh.PR.MergeQueueRequired || !readyToMerge(fresh, review, false) {
		return MergeResult{}, ErrSubPRNotReady
	}
	standing, err := s.verdicts.ReviewStanding(ctx, tracked.SessionID, tracked.URL, expectedHead)
	if err != nil {
		return MergeResult{}, fmt.Errorf("read review verdict: %w", err)
	}
	if standing.Running || standing.ChangesRequested || !project.IssuePart && !standing.Approved {
		return MergeResult{}, ErrSubPRNotReady
	}

	out, err := s.merger.MergePullRequest(ctx, ports.SCMMergeRequest{PR: ref, ExpectedHeadSHA: expectedHead, Method: ports.SCMMergeMerge})
	if err != nil {
		return MergeResult{}, mapMergeError(err)
	}
	mergedAt := s.clock().UTC()
	s.recordMerge(ctx, tracked, fresh, out.MergeCommitSHA, mergedAt)
	return MergeResult{
		PRNumber:       tracked.Number,
		Method:         string(ports.SCMMergeMerge),
		State:          domain.PRStateMerged,
		MergeCommitSHA: out.MergeCommitSHA,
		StateChangedAt: mergedAt,
	}, nil
}

// SyncBranch brings a final PR's issue branch up to date with the default
// branch by merging the default branch into it, never by rebasing. It only
// acts for an orchestrator on a PR targeting the default branch, and not while
// open sub-PRs still target the issue branch: they merge first. Conflicts come
// back as ErrSyncConflicts for a sync worker to resolve.
func (s *ActionService) SyncBranch(ctx context.Context, request SyncBranchRequest) error {
	if s.callers == nil {
		return errors.New("pr: branch sync is not configured")
	}
	callerProject, isOrchestrator, err := s.orchestratorCaller(ctx)
	if err != nil {
		return err
	}
	if !isOrchestrator {
		return ErrSubPRNotOrchestrator
	}
	return s.syncBranch(ctx, request, func(tracked domain.PullRequest, project SubPRProject) error {
		if project.ProjectID != callerProject {
			return ErrSubPRNotOrchestrator
		}
		return s.guardPROwner(ctx, tracked.URL)
	})
}

// SyncIssueBranch is SyncBranch for the daemon's own work flow. It is never
// exposed over HTTP.
func (s *ActionService) SyncIssueBranch(ctx context.Context, request SyncBranchRequest) error {
	return s.syncBranch(ctx, request, func(domain.PullRequest, SubPRProject) error { return nil })
}

func (s *ActionService) syncBranch(ctx context.Context, request SyncBranchRequest, authorize func(domain.PullRequest, SubPRProject) error) error {
	prNumber, err := parsePRNumber(request.PRID)
	if err != nil || strings.TrimSpace(request.PRURL) == "" {
		return fmt.Errorf("%w: invalid pull request identity", ErrInvalidPR)
	}
	if s.store == nil || s.updater == nil || s.projects == nil {
		return errors.New("pr: branch sync is not configured")
	}
	expectedHead := strings.ToLower(strings.TrimSpace(request.ExpectedHeadSHA))
	if !gitSHAPattern.MatchString(expectedHead) {
		return fmt.Errorf("%w: invalid expected head", ErrInvalidPR)
	}
	tracked, ok, err := s.store.GetPR(ctx, request.PRURL)
	if err != nil {
		return fmt.Errorf("load pull request: %w", err)
	}
	if !ok || tracked.Number != prNumber {
		return ErrPRNotFound
	}
	if tracked.Merged || tracked.Closed {
		return ErrPRNotMergeable
	}
	project, err := s.projects.ProjectForPR(ctx, tracked.URL)
	if err != nil {
		return fmt.Errorf("resolve project default branch: %w", err)
	}
	if err := authorize(tracked, project); err != nil {
		return err
	}
	def := strings.TrimSpace(project.DefaultBranch)
	if def == "" || strings.TrimSpace(tracked.TargetBranch) != def || strings.TrimSpace(tracked.SourceBranch) == def {
		return ErrSyncNotFinalPR
	}
	if !strings.EqualFold(expectedHead, tracked.HeadSHA) {
		return ErrPRHeadChanged
	}
	lister, ok := s.store.(openSubPRLister)
	if !ok {
		return errors.New("pr: branch sync is not configured")
	}
	open, err := lister.ListOpenPRsTargeting(ctx, tracked.SourceBranch)
	if err != nil {
		return fmt.Errorf("list sub-PRs of the issue branch: %w", err)
	}
	for _, sub := range open {
		if !sub.Draft && !sub.Merged && !sub.Closed {
			return ErrSyncSubPRsPending
		}
	}
	repo, ok := scmRepoForPR(tracked)
	if !ok {
		return fmt.Errorf("%w: pull request repository is unknown", ErrPRPreconditions)
	}
	err = s.updater.UpdatePullRequestBranch(ctx, ports.SCMBranchUpdateRequest{
		PR:              ports.SCMPRRef{Repo: repo, Number: tracked.Number, URL: tracked.URL},
		ExpectedHeadSHA: expectedHead,
	})
	switch {
	case err == nil:
	case errors.Is(err, ports.ErrSCMNotMergeable):
		return fmt.Errorf("%w: %w", ErrSyncConflicts, err)
	case errors.Is(err, ports.ErrSCMHeadChanged):
		return fmt.Errorf("%w: %w", ErrPRHeadChanged, err)
	default:
		return mapMutationError("update pull request branch", err)
	}
	if s.refresher != nil {
		s.refresher.RequestReviewRefresh(tracked.URL)
	}
	return nil
}
