package pr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// ErrAutoIntegrateWait says a fact is not settled yet: look again later.
var ErrAutoIntegrateWait = errors.New("pr: not ready to integrate yet")

// IntegrationRefused says Delegient will not merge this head on its own, and
// why, in words for the person.
type IntegrationRefused struct{ Reason string }

func (e *IntegrationRefused) Error() string { return "pr: not integrated: " + e.Reason }

func refused(reason string) error { return &IntegrationRefused{Reason: reason} }

// AutoIntegrateRequest is Delegient's own merge of finished work.
type AutoIntegrateRequest struct {
	PRURL           string
	ExpectedHeadSHA string
	// MinorFindingsOnly says the review still lists only minor errors past the
	// last correction round, which do not block.
	MinorFindingsOnly bool
	// OwnReviewIDs are Delegient's own reviews, whose comments the verdict
	// above already accounts for.
	OwnReviewIDs []string
}

// AutoIntegrate squash-merges finished work into the default branch when the
// project allows it. It is for the daemon's work flow alone: no route or
// command reaches it, so no agent can. It re-reads every fact from the provider
// and merges only with a review approved on the exact head, CI that ran and
// passed, no conflicts and nothing else the repository asks for.
func (s *ActionService) AutoIntegrate(ctx context.Context, request AutoIntegrateRequest) error {
	if s.store == nil || s.merger == nil || s.reader == nil || s.projects == nil || s.verdicts == nil {
		return errors.New("pr: automatic integration is not configured")
	}
	tracked, ok, err := s.store.GetPR(ctx, request.PRURL)
	if err != nil {
		return fmt.Errorf("load pull request: %w", err)
	}
	if !ok {
		return ErrPRNotFound
	}
	head := strings.ToLower(strings.TrimSpace(request.ExpectedHeadSHA))
	if tracked.Draft || tracked.Merged || tracked.Closed || !gitSHAPattern.MatchString(head) || !strings.EqualFold(head, tracked.HeadSHA) {
		return ErrAutoIntegrateWait
	}
	project, err := s.projects.ProjectForPR(ctx, tracked.URL)
	if err != nil {
		return fmt.Errorf("resolve project: %w", err)
	}
	if !project.AutoIntegrate || !project.HasRepo {
		return refused("automatic integration is off for this project.")
	}
	def := strings.TrimSpace(project.DefaultBranch)
	if def == "" || tracked.TargetBranch != def || headIsDefaultBranch(tracked, def) {
		return refused("the pull request does not go into the default branch.")
	}
	standing, err := s.verdicts.ReviewStanding(ctx, tracked.SessionID, tracked.URL, head)
	if err != nil {
		return fmt.Errorf("read review verdict: %w", err)
	}
	switch {
	case standing.Running:
		return ErrAutoIntegrateWait
	case standing.ChangesRequested && !request.MinorFindingsOnly:
		return refused("the review asks for changes.")
	case !standing.Approved && !standing.ChangesRequested:
		return refused("no review approved the latest version.")
	}
	repo, ok := scmRepoForPR(tracked)
	if !ok {
		return refused("the repository of the pull request is unknown.")
	}
	ref := ports.SCMPRRef{Repo: repo, Number: tracked.Number, URL: tracked.URL}
	if err := s.guardStackedMerge(ctx, ref); err != nil {
		return refused("it is stacked on another open pull request.")
	}
	fresh, review, err := s.fetchMergeReadiness(ctx, ref)
	if err != nil {
		return err
	}
	if !strings.EqualFold(fresh.PR.HeadSHA, head) || fresh.PR.Draft || fresh.PR.Merged || fresh.PR.Closed || fresh.CI.HeadSHA != fresh.PR.HeadSHA {
		return ErrAutoIntegrateWait
	}
	if strings.TrimSpace(fresh.PR.TargetBranch) != def || fresh.PR.HeadIsDefaultBranch {
		return refused("the pull request does not go into the default branch.")
	}
	if fresh.PR.MergeQueue != nil || fresh.PR.MergeQueueRequired {
		return refused("the repository uses a merge queue.")
	}
	if hasNoChecks(fresh.CI) {
		if s.noChecksSettled(ctx, repo, fresh) {
			return refused("no CI ran on it.")
		}
		return ErrAutoIntegrateWait
	}
	switch domain.CIState(fresh.CI.Summary) {
	case domain.CIPassing:
	case domain.CIFailing:
		return refused("CI is not green.")
	default:
		return ErrAutoIntegrateWait
	}
	switch decision := domain.ReviewDecision(review.Decision); {
	case decision == domain.ReviewRequired:
		return refused("the repository requires another approval.")
	case decision == domain.ReviewChangesRequest && !request.MinorFindingsOnly:
		return refused("a review on the pull request asks for changes.")
	}
	switch domain.Mergeability(fresh.Mergeability.State) {
	case domain.MergeMergeable:
	case domain.MergeConflicting:
		return refused("it has conflicts.")
	case domain.MergeBlocked:
		return refused("the repository blocks the merge, for example because it requires another approval.")
	default:
		return ErrAutoIntegrateWait
	}
	if review.Partial {
		return refused("not every review comment could be read.")
	}
	open := slices.DeleteFunc(slices.Clone(review.Threads), func(t ports.SCMReviewThreadObservation) bool {
		return onlyFromReviews(t, request.OwnReviewIDs)
	})
	if hasUnresolvedHumanComments(open) {
		return refused("it has unresolved review comments.")
	}

	out, err := s.merger.MergePullRequest(ctx, ports.SCMMergeRequest{PR: ref, ExpectedHeadSHA: head, Method: ports.SCMMergeSquash})
	if errors.Is(err, ports.ErrSCMHeadChanged) {
		return ErrAutoIntegrateWait
	}
	if err != nil {
		return refused("the repository refused the merge: " + domain.SanitizeControlChars(err.Error()))
	}
	s.recordMerge(ctx, tracked, fresh, out.MergeCommitSHA, s.clock().UTC())
	return nil
}

// onlyFromReviews reports a thread every comment of which belongs to those
// reviews. It is read from the fresh thread: a person may have replied since.
func onlyFromReviews(thread ports.SCMReviewThreadObservation, reviewIDs []string) bool {
	return len(thread.Comments) > 0 && !slices.ContainsFunc(thread.Comments, func(c ports.SCMReviewCommentObservation) bool {
		return !slices.Contains(reviewIDs, c.ReviewID)
	})
}
