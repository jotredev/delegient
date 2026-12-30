package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMBranchDiscarder = (*Provider)(nil)

const basePRPageSize = 100

type gitlabBranch struct {
	Commit struct {
		ID string `json:"id"`
	} `json:"commit"`
	Protected bool `json:"protected"`
	Default   bool `json:"default"`
}

func branchPath(repo ports.SCMRepo, branch string) string {
	return "/projects/" + projectPath(repo.Owner, repo.Name) + "/repository/branches/" + url.PathEscape(branch)
}

// readBranch answers with an empty commit for a branch that does not exist.
func readBranch(ctx context.Context, c *Client, repo ports.SCMRepo, branch string) (gitlabBranch, error) {
	var out gitlabBranch
	resp, err := c.doGET(ctx, branchPath(repo, branch), nil)
	if resp.StatusCode == http.StatusNotFound {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return out, fmt.Errorf("gitlab scm: decode branch: %w", err)
	}
	if out.Commit.ID == "" {
		return out, fmt.Errorf("gitlab scm: branch %q has no commit", branch)
	}
	return out, nil
}

// InspectBranch implements ports.SCMBranchDiscarder.
func (p *Provider) InspectBranch(ctx context.Context, repo ports.SCMRepo, branch string) (ports.SCMBranch, error) {
	var out ports.SCMBranch
	c, err := p.clientForRepoErr(repo)
	if err != nil {
		return out, err
	}
	got, err := readBranch(ctx, c, repo, branch)
	if err != nil || got.Commit.ID == "" {
		return out, err
	}
	out.Tip, out.Protected, out.Default = got.Commit.ID, got.Protected, got.Default
	resp, err := c.doGET(ctx, "/projects/"+projectPath(repo.Owner, repo.Name)+"/merge_requests",
		url.Values{"state": {"opened"}, "target_branch": {branch}, "per_page": {fmt.Sprint(basePRPageSize)}})
	if err != nil {
		return out, err
	}
	var mrs []struct {
		SourceBranch    string `json:"source_branch"`
		SourceProjectID int    `json:"source_project_id"`
		TargetProjectID int    `json:"target_project_id"`
	}
	if err := json.Unmarshal(resp.Body, &mrs); err != nil {
		return out, fmt.Errorf("gitlab scm: decode merge requests: %w", err)
	}
	for _, mr := range mrs {
		if mr.SourceProjectID != mr.TargetProjectID {
			mr.SourceBranch = ""
		}
		out.BasePRs = append(out.BasePRs, mr.SourceBranch)
	}
	// A full page may not be all of them.
	if len(mrs) == basePRPageSize {
		out.BasePRs = append(out.BasePRs, "")
	}
	return out, nil
}

// DeleteBranchAt implements ports.SCMBranchDiscarder. GitLab's delete takes no
// expected commit, so it is read again right before. GitLab closes the merge
// requests of a branch that is deleted.
func (p *Provider) DeleteBranchAt(ctx context.Context, repo ports.SCMRepo, branch, tip string) (string, error) {
	c, err := p.clientForRepoErr(repo)
	if err != nil {
		return "", err
	}
	got, err := readBranch(ctx, c, repo, branch)
	switch {
	case err != nil:
		return "", err
	case got.Commit.ID == "":
		return "", nil // already gone
	case got.Commit.ID != tip:
		return "it changed while it was being checked", nil
	}
	resp, err := c.doWrite(ctx, http.MethodDelete, branchPath(repo, branch), nil, nil)
	switch {
	case err == nil, resp.StatusCode == http.StatusNotFound:
		return "", nil
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest:
		return "GitLab refused to delete it: " + err.Error(), nil
	}
	return "", err
}
