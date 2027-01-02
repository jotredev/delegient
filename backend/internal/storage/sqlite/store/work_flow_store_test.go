package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// What was already done for a pull request survives a restart.
func TestWorkFlowRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	in := domain.WorkFlow{PRURL: "pr1", ProjectID: "p1", SessionID: orch.ID, FixNumber: 2, CIFixes: 1,
		SentFeedback: map[string]int{"comment:c1": 1, "review:r2": 2}, UpdatedAt: wfNow}
	if err := s.SaveWorkFlow(ctx, in); err != nil {
		t.Fatal(err)
	}
	out, found, err := s.GetWorkFlow(ctx, "pr1")
	if err != nil || !found || !reflect.DeepEqual(out.SentFeedback, in.SentFeedback) || out.FixNumber != 2 || out.CIFixes != 1 {
		t.Fatalf("work flow = %+v found %v err %v", out, found, err)
	}
}
