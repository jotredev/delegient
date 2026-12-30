package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMBranchCleaner = (*Provider)(nil)

const branchStateQuery = `query($owner: String!, $name: String!, $ref: String!, $branch: String!) {
  repository(owner: $owner, name: $name) {
    id
    defaultBranchRef { name }
    ref(qualifiedName: $ref) { target { oid } }
    asHead: pullRequests(states: [OPEN], headRefName: $branch) { totalCount }
    asBase: pullRequests(states: [OPEN], baseRefName: $branch) { totalCount }
  }
}`

// updateRefs deletes a ref when the new object id is all zeros, and only while
// the ref still points at beforeOid.
const deleteRefMutation = `mutation($repo: ID!, $name: GitRefname!, $before: GitObjectID!, $after: GitObjectID!) {
  updateRefs(input: {repositoryId: $repo, refUpdates: [{name: $name, beforeOid: $before, afterOid: $after}]}) {
    clientMutationId
  }
}`

type branchState struct {
	RepoID, DefaultBranch, Tip string
	OpenPRs                    int
}

// MergedPR reports the merge fact and the last head commit of a pull request.
func (p *Provider) MergedPR(ctx context.Context, pr ports.SCMPRRef) (ports.SCMMergedPR, error) {
	resp, err := p.client.doREST(ctx, http.MethodGet,
		repoPath(pr.Repo.Owner, pr.Repo.Name, "pulls", strconv.Itoa(pr.Number)), nil, nil)
	if err != nil {
		return ports.SCMMergedPR{}, err
	}
	var body struct {
		Merged bool `json:"merged"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		return ports.SCMMergedPR{}, fmt.Errorf("github scm: decode pull request: %w", err)
	}
	return ports.SCMMergedPR{Merged: body.Merged, HeadSHA: body.Head.SHA, BaseBranch: body.Base.Ref}, nil
}

// DeleteMergedBranch implements ports.SCMBranchCleaner.
func (p *Provider) DeleteMergedBranch(ctx context.Context, repo ports.SCMRepo, branch, mergedHead string) (string, error) {
	if repo.Owner == "" || repo.Name == "" || branch == "" || !mergeHeadSHAPattern.MatchString(mergedHead) {
		return "", fmt.Errorf("github scm: invalid branch cleanup request")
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
	case state.OpenPRs > 0:
		return "an open pull request uses it", nil
	}
	if state.Tip != mergedHead {
		contained, err := p.contains(ctx, repo, mergedHead, state.Tip)
		if err != nil {
			return "", err
		}
		if !contained {
			return "it has commits that are not in the merged pull request", nil
		}
	}
	return p.deleteRef(ctx, repo, state.RepoID, branch, state.Tip)
}

// deleteRef removes branch only while it still points at tip.
func (p *Provider) deleteRef(ctx context.Context, repo ports.SCMRepo, repoID, branch, tip string) (string, error) {
	_, err := p.client.doGraphQL(ctx, deleteRefMutation, map[string]any{
		"repo": repoID, "name": "refs/heads/" + branch, "before": tip, "after": strings.Repeat("0", len(tip)),
	})
	if err == nil {
		return "", nil
	}
	after, readErr := p.branchState(ctx, repo, branch)
	switch {
	case readErr != nil:
		return "", err
	case after.Tip == "":
		return "", nil
	case after.Tip != tip:
		return "it changed while it was being checked", nil
	case errors.Is(err, errGraphQL) && refusesDelete(err):
		return "GitHub refused to delete it: " + err.Error(), nil
	}
	return "", err
}

// refusesDelete reports a rejection that repeating will not change. GitHub
// reports its own passing failures the same way, so only known ones count.
func refusesDelete(err error) bool {
	message := strings.ToLower(err.Error())
	return slices.ContainsFunc([]string{"protected", "rule violation", "not accessible", "permission"},
		func(reason string) bool { return strings.Contains(message, reason) })
}

func (p *Provider) branchState(ctx context.Context, repo ports.SCMRepo, branch string) (branchState, error) {
	data, err := p.client.doGraphQL(ctx, branchStateQuery, map[string]any{
		"owner": repo.Owner, "name": repo.Name, "ref": "refs/heads/" + branch, "branch": branch,
	})
	if err != nil {
		return branchState{}, err
	}
	raw, err := json.Marshal(data["repository"])
	if err != nil {
		return branchState{}, fmt.Errorf("github scm: encode repository: %w", err)
	}
	var decoded *struct {
		ID               string `json:"id"`
		DefaultBranchRef *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
		Ref *struct {
			Target struct {
				OID string `json:"oid"`
			} `json:"target"`
		} `json:"ref"`
		AsHead *struct {
			TotalCount int `json:"totalCount"`
		} `json:"asHead"`
		AsBase *struct {
			TotalCount int `json:"totalCount"`
		} `json:"asBase"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return branchState{}, fmt.Errorf("github scm: decode repository: %w", err)
	}
	// Anything missing means the branch cannot be checked.
	if decoded == nil || decoded.ID == "" || decoded.DefaultBranchRef == nil || decoded.AsHead == nil || decoded.AsBase == nil {
		return branchState{}, fmt.Errorf("github scm: incomplete repository answer for branch %q", branch)
	}
	state := branchState{
		RepoID: decoded.ID, DefaultBranch: decoded.DefaultBranchRef.Name,
		OpenPRs: decoded.AsHead.TotalCount + decoded.AsBase.TotalCount,
	}
	if decoded.Ref != nil {
		if state.Tip = decoded.Ref.Target.OID; state.Tip == "" {
			return branchState{}, fmt.Errorf("github scm: branch %q has no commit", branch)
		}
	}
	return state, nil
}

// contains reports whether every commit of tip is in head. Commits GitHub
// cannot compare are not contained.
func (p *Provider) contains(ctx context.Context, repo ports.SCMRepo, head, tip string) (bool, error) {
	resp, err := p.client.doREST(ctx, http.MethodGet,
		repoPath(repo.Owner, repo.Name, "compare", head+"..."+tip), nil, nil)
	if err != nil {
		if resp.StatusCode == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		return false, fmt.Errorf("github scm: decode comparison: %w", err)
	}
	return body.Status == "behind" || body.Status == "identical", nil
}
