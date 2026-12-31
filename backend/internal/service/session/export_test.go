package session

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// DeletionHarness is the orchestrator deletion fixture for external tests,
// which can wire packages that import this one.
type DeletionHarness struct {
	Svc         *Service
	Store       *sqlite.Store
	DataDir     string
	Lead        func() domain.SessionID
	Worker      func(name string, parent domain.SessionID) domain.SessionID
	PullRequest func(id domain.SessionID, number int, merged bool)
}

func NewDeletionHarness(t *testing.T) DeletionHarness {
	f := newOrchestratorFixture(t)
	return DeletionHarness{
		Svc: f.svc, Store: f.store, DataDir: f.dataDir,
		Lead: func() domain.SessionID { return f.orchestrator(t) },
		Worker: func(name string, parent domain.SessionID) domain.SessionID {
			return f.worker(t, name, parent, domain.ActivityIdle)
		},
		PullRequest: func(id domain.SessionID, number int, merged bool) { f.pr(t, id, number, merged, "main", "") },
	}
}
