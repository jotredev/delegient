package review

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestReviewerEnvTakesTheWorkersSessionEnv(t *testing.T) {
	sessionEnv := func(_ context.Context, id domain.SessionID, projectEnv map[string]string) map[string]string {
		if id != "w-1" {
			return nil
		}
		return map[string]string{"GOCACHE": "/data/caches/o-1/go-build"}
	}
	l := NewLauncher(nil, nil, t.TempDir(), WithSessionEnv(sessionEnv)).(*agentLauncher)

	env := l.runtimeEnv(context.Background(), LaunchSpec{WorkerID: "w-1"}, nil, nil, nil)
	if env["GOCACHE"] != "/data/caches/o-1/go-build" {
		t.Fatalf("GOCACHE=%q", env["GOCACHE"])
	}
}
