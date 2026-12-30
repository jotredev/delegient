package github

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMBranchDiscarder = (*Provider)(nil)

const discardBranchQuery = `query($owner: String!, $name: String!, $ref: String!, $branch: String!) {
  repository(owner: $owner, name: $name) {
    defaultBranchRef { name }
    ref(qualifiedName: $ref) { target { oid } branchProtectionRule { id } }
    asBase: pullRequests(states: [OPEN], baseRefName: $branch, first: 100) {
      totalCount
      nodes { headRefName isCrossRepository }
    }
  }
}`

// InspectBranch implements ports.SCMBranchDiscarder.
func (p *Provider) InspectBranch(ctx context.Context, repo ports.SCMRepo, branch string) (ports.SCMBranch, error) {
	var out ports.SCMBranch
	data, err := p.client.doGraphQL(ctx, discardBranchQuery, map[string]any{
		"owner": repo.Owner, "name": repo.Name, "ref": "refs/heads/" + branch, "branch": branch,
	})
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(data["repository"])
	if err != nil {
		return out, fmt.Errorf("github scm: encode repository: %w", err)
	}
	var decoded *struct {
		DefaultBranchRef *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
		Ref *struct {
			Target struct {
				OID string `json:"oid"`
			} `json:"target"`
			BranchProtectionRule *struct {
				ID string `json:"id"`
			} `json:"branchProtectionRule"`
		} `json:"ref"`
		AsBase *struct {
			TotalCount int `json:"totalCount"`
			Nodes      []struct {
				HeadRefName       string `json:"headRefName"`
				IsCrossRepository bool   `json:"isCrossRepository"`
			} `json:"nodes"`
		} `json:"asBase"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return out, fmt.Errorf("github scm: decode repository: %w", err)
	}
	// Anything missing means the branch cannot be checked.
	if decoded == nil || decoded.DefaultBranchRef == nil || decoded.AsBase == nil {
		return out, fmt.Errorf("github scm: incomplete repository answer for branch %q", branch)
	}
	out.Default = branch == decoded.DefaultBranchRef.Name
	if decoded.Ref != nil {
		if out.Tip = decoded.Ref.Target.OID; out.Tip == "" {
			return out, fmt.Errorf("github scm: branch %q has no commit", branch)
		}
		out.Protected = decoded.Ref.BranchProtectionRule != nil
	}
	for _, pr := range decoded.AsBase.Nodes {
		if pr.IsCrossRepository {
			pr.HeadRefName = ""
		}
		out.BasePRs = append(out.BasePRs, pr.HeadRefName)
	}
	for range decoded.AsBase.TotalCount - len(decoded.AsBase.Nodes) {
		out.BasePRs = append(out.BasePRs, "")
	}
	return out, nil
}

// DeleteBranchAt implements ports.SCMBranchDiscarder. GitHub closes the pull
// requests of a branch that is deleted.
func (p *Provider) DeleteBranchAt(ctx context.Context, repo ports.SCMRepo, branch, tip string) (string, error) {
	if repo.Owner == "" || repo.Name == "" || branch == "" || tip == "" {
		return "", fmt.Errorf("github scm: invalid branch deletion request")
	}
	state, err := p.branchState(ctx, repo, branch)
	if err != nil {
		return "", err
	}
	switch {
	case state.Tip == "":
		return "", nil // already gone
	case branch == state.DefaultBranch:
		return "it is the default branch", nil
	case state.Tip != tip:
		return "it changed while it was being checked", nil
	}
	return p.deleteRef(ctx, repo, state.RepoID, branch, tip)
}
