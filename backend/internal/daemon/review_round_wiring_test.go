package daemon

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// The lifecycle names a review notice's round only when its store lists a
// worker's review runs; the daemon's store must keep doing so.
var _ interface {
	ListReviewRunsBySession(ctx context.Context, id domain.SessionID) ([]domain.ReviewRun, error)
} = (*sqlite.Store)(nil)
