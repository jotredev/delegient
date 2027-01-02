package pr

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// HeadHasNoChecks reports that the provider confirms nothing checks the PR's
// current head, so its unknown CI has nothing to wait for.
func (s *ActionService) HeadHasNoChecks(ctx context.Context, prURL string) (bool, error) {
	if s.store == nil || s.reader == nil {
		return false, nil
	}
	tracked, ok, err := s.store.GetPR(ctx, prURL)
	if err != nil || !ok {
		return false, err
	}
	repo, ok := scmRepoForPR(tracked)
	if !ok {
		return false, nil
	}
	fresh, _, err := s.fetchMergeReadiness(ctx, ports.SCMPRRef{Repo: repo, Number: tracked.Number, URL: tracked.URL})
	if err != nil {
		return false, err
	}
	return s.noChecksSettled(ctx, repo, fresh), nil
}
