package session

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// ErrPRNotTracked means the orchestrator has no such pull request yet.
var ErrPRNotTracked = errors.New("session: pr not tracked")

// RefreshTrackedPR re-reads from the provider a pull request an orchestrator
// already tracks, so a review of its final PR covers the commit really on it.
// ClaimPR refuses orchestrators, so this never attaches or moves a PR.
func (s *Service) RefreshTrackedPR(ctx context.Context, id domain.SessionID, prURL string) error {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil {
		return fmt.Errorf("get %s: %w", id, err)
	}
	if !ok || rec.IsTerminated || rec.Kind != domain.KindOrchestrator {
		return ErrSessionNotClaimable
	}
	if s.scm == nil || s.prClaimer == nil {
		return ErrSCMUnavailable
	}
	prs, err := s.store.ListPRsBySession(ctx, id)
	if err != nil {
		return fmt.Errorf("list PRs of %s: %w", id, err)
	}
	i := slices.IndexFunc(prs, func(pr domain.PullRequest) bool { return pr.URL == prURL || pr.HTMLURL == prURL })
	if i < 0 {
		return ErrPRNotTracked
	}
	tracked := prs[i]
	repo, err := scmRepoForClaim(tracked.URL)
	if err != nil {
		return err
	}
	ref := ports.SCMPRRef{Repo: repo, Number: tracked.Number, URL: tracked.URL}
	obs, err := s.fetchClaimObservation(ctx, ref)
	if err != nil {
		return err
	}
	if obs.PR.Merged || obs.PR.Closed {
		return ErrPRNotOpen
	}
	if obs.PR.HeadSHA == "" {
		return ErrSCMUnavailable
	}
	// Keep the stored identity, so the refresh updates that row.
	obs.PR.URL, obs.PR.Number = tracked.URL, tracked.Number
	reviewMode, err := s.enrichClaimReviews(ctx, ref, &obs)
	if err != nil {
		return err
	}
	pr, checks, reviews, threads, comments := claimRowsFromSCM(id, obs, reviewMode, s.clock().UTC(), rec)
	_, err = s.prClaimer.ClaimPR(ctx, pr, checks, reviews, threads, comments, reviewMode, false)
	return err
}
