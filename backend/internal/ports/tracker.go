package ports

import (
	"context"
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Tracker is the outbound read-only port for issue trackers:
//
//   - Get returns a normalized snapshot of one issue, used by spawn-bootstrap
//     to hydrate the agent prompt.
//   - List returns a filtered slice of issues in a repo, used when the SM
//     needs to enumerate work (e.g. backlog view, status sweeps).
//   - Preflight verifies the configured credential is actually valid against
//     the provider so daemons fail fast at startup, not at first request.
//
// Provider differences are absorbed inside each adapter via
// domain.NormalizedIssueState. Richer per-provider metadata belongs behind a
// separate port.
type Tracker interface {
	Get(ctx context.Context, id domain.TrackerID) (domain.Issue, error)
	List(ctx context.Context, repo domain.TrackerRepo, filter domain.ListFilter) ([]domain.Issue, error)
	Preflight(ctx context.Context) error
}

// ErrIssueNotCreated marks a failed CreateIssue that certainly created nothing.
// Any other error leaves the outcome unknown, and the caller must look for the
// issue before asking again.
var ErrIssueNotCreated = errors.New("tracker: the issue was not created")

// IssueCreator opens issues. It is optional: Tracker itself only reads.
type IssueCreator interface {
	CreateIssue(ctx context.Context, repo domain.TrackerRepo, title, body string) (domain.Issue, error)
}

// SubIssueLinker files an issue under a parent as its native sub-issue. It is
// optional.
type SubIssueLinker interface {
	LinkSubIssue(ctx context.Context, repo domain.TrackerRepo, parent, child int) error
}
