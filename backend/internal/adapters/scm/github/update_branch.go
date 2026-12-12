package github

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMBranchUpdater = (*Provider)(nil)

// UpdatePullRequestBranch merges the PR's base branch into its head branch
// through GitHub's "update a pull request branch" endpoint. That endpoint
// merges and never rebases, so open PRs that branch from the head stay valid.
// expected_head_sha is GitHub's compare-and-swap guard.
func (p *Provider) UpdatePullRequestBranch(ctx context.Context, request ports.SCMBranchUpdateRequest) error {
	if p == nil || p.client == nil {
		return fmt.Errorf("github scm: branch update provider is not configured")
	}
	if request.PR.Number <= 0 || strings.TrimSpace(request.PR.Repo.Owner) == "" || strings.TrimSpace(request.PR.Repo.Name) == "" {
		return fmt.Errorf("github scm: invalid pull request reference")
	}
	expectedHead := strings.TrimSpace(request.ExpectedHeadSHA)
	if !mergeHeadSHAPattern.MatchString(expectedHead) {
		return fmt.Errorf("github scm: invalid expected head sha")
	}
	payload := struct {
		ExpectedHeadSHA string `json:"expected_head_sha"`
	}{ExpectedHeadSHA: expectedHead}
	resp, err := p.client.doREST(ctx, http.MethodPut,
		repoPath(request.PR.Repo.Owner, request.PR.Repo.Name, "pulls", strconv.Itoa(request.PR.Number), "update-branch"),
		nil, payload)
	if err == nil {
		return nil
	}
	switch resp.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("%w: %w", ports.ErrSCMNotFound, err)
	case http.StatusConflict:
		return fmt.Errorf("%w: %w", ports.ErrSCMHeadChanged, err)
	case http.StatusUnprocessableEntity:
		if strings.Contains(strings.ToLower(err.Error()), "expected head sha") {
			return fmt.Errorf("%w: %w", ports.ErrSCMHeadChanged, err)
		}
		return fmt.Errorf("%w: %w", ports.ErrSCMNotMergeable, err)
	default:
		return err
	}
}
