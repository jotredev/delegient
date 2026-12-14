package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

type stubSessionReader struct {
	sess domain.Session
	err  error
}

func (s stubSessionReader) Get(context.Context, domain.SessionID) (domain.Session, error) {
	return s.sess, s.err
}

func TestWorkflowFactsGetSessionMapsNotFound(t *testing.T) {
	ctx := context.Background()
	missing := workflowFacts{sessions: stubSessionReader{err: apierr.NotFound("SESSION_NOT_FOUND", "Unknown session")}}
	if _, found, err := missing.GetSession(ctx, "x"); found || err != nil {
		t.Fatalf("not found must map to found=false without error: %v %v", found, err)
	}
	boom := errors.New("db down")
	broken := workflowFacts{sessions: stubSessionReader{err: boom}}
	if _, _, err := broken.GetSession(ctx, "x"); !errors.Is(err, boom) {
		t.Fatalf("other errors must surface: %v", err)
	}
	live := domain.Session{}
	live.ID = "w1"
	ok := workflowFacts{sessions: stubSessionReader{sess: live}}
	if got, found, err := ok.GetSession(ctx, "w1"); err != nil || !found || got.ID != "w1" {
		t.Fatalf("got %v %v %v", got.ID, found, err)
	}
}
