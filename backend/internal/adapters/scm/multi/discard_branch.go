package multi

import (
	"context"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMBranchDiscarder = (*Provider)(nil)

func (m *Provider) discarder(key string) (ports.SCMBranchDiscarder, error) {
	p, err := m.resolve(key)
	if err != nil {
		return nil, err
	}
	d, ok := p.(ports.SCMBranchDiscarder)
	if !ok {
		return nil, fmt.Errorf("%w: branch deletion for provider %q", ports.ErrSCMUnsupported, key)
	}
	return d, nil
}

// InspectBranch delegates to the sub-provider matching repo.Provider.
func (m *Provider) InspectBranch(ctx context.Context, repo ports.SCMRepo, branch string) (ports.SCMBranch, error) {
	d, err := m.discarder(repo.Provider)
	if err != nil {
		return ports.SCMBranch{}, err
	}
	return d.InspectBranch(ctx, repo, branch)
}

// DeleteBranchAt delegates to the sub-provider matching repo.Provider.
func (m *Provider) DeleteBranchAt(ctx context.Context, repo ports.SCMRepo, branch, tip string) (string, error) {
	d, err := m.discarder(repo.Provider)
	if err != nil {
		return "", err
	}
	return d.DeleteBranchAt(ctx, repo, branch, tip)
}
