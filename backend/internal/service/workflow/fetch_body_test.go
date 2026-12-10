package workflow

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakeBodies struct {
	mu     sync.Mutex
	bodies map[int]string
	calls  []int
	fail   bool
}

func (f *fakeBodies) IssueBody(_ context.Context, _ domain.ProjectID, number int) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, number)
	if f.fail {
		return "", false
	}
	b, ok := f.bodies[number]
	return b, ok
}

func putWithBodies(t *testing.T, bodies *fakeBodies, nodes ...domain.WorkflowNode) *planStore {
	t.Helper()
	st := &planStore{fakeStore: newFakeStore(nodes...)}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{}}
	for _, n := range nodes {
		ff.snaps[n.ID] = Snapshot{}
	}
	ff.sessions = map[domain.SessionID]domain.Session{"orch": {ID: "orch", Kind: domain.KindOrchestrator, ProjectID: "p1"}}
	svc := New(Deps{Store: st, Facts: ff, IssueBodies: bodies, Clock: func() time.Time { return t0 }})
	in := domain.WorkflowPlanInput{ProjectID: "p1", OrchestratorSessionID: "orch", IssueNumber: 19}
	for _, n := range nodes {
		in.Nodes = append(in.Nodes, domain.WorkflowNodeInput{Kind: domain.WorkflowNodeWorker, SubIssueNumber: n.SubIssueNumber})
	}
	if _, err := svc.PutPlan(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	svc.waitBackground()
	return st
}

func TestPutPlanFetchesMissingBodyOnce(t *testing.T) {
	bodies := &fakeBodies{bodies: map[int]string{1: "## Goal\ng\n"}}
	st := putWithBodies(t, bodies, domain.WorkflowNode{ID: "a", SubIssueNumber: 1})
	if got := st.plan.Nodes[0].Brief; got == nil || got.Body != "## Goal\ng" {
		t.Fatalf("brief = %+v", got)
	}
	if len(bodies.calls) != 1 {
		t.Fatalf("fetched %d times, want once", len(bodies.calls))
	}
	view := briefView(st.plan.Nodes[0].Brief)
	if view.Goal != "g" {
		t.Fatalf("the fetched body must feed the sections: %+v", view)
	}
}

func TestPutPlanExplicitBodyWinsOverTracker(t *testing.T) {
	bodies := &fakeBodies{bodies: map[int]string{1: "from tracker", 2: "from tracker"}}
	st := putWithBodies(t, bodies,
		domain.WorkflowNode{ID: "a", SubIssueNumber: 1, Brief: &domain.WorkflowNodeBrief{Body: "explicit"}},
		domain.WorkflowNode{ID: "b", SubIssueNumber: 2},
	)
	if st.plan.Nodes[0].Brief.Body != "explicit" {
		t.Fatalf("explicit body replaced: %q", st.plan.Nodes[0].Brief.Body)
	}
	if len(bodies.calls) != 1 || bodies.calls[0] != 2 {
		t.Fatalf("only the node without a body is fetched: %v", bodies.calls)
	}
}

func TestPutPlanTrackerFailureIsHarmless(t *testing.T) {
	st := putWithBodies(t, &fakeBodies{fail: true}, domain.WorkflowNode{ID: "a", SubIssueNumber: 1})
	if st.plan.Nodes[0].Brief != nil {
		t.Fatalf("brief must stay absent: %+v", st.plan.Nodes[0].Brief)
	}
	st = putWithBodies(t, &fakeBodies{bodies: map[int]string{1: "  \n"}}, domain.WorkflowNode{ID: "a", SubIssueNumber: 1})
	if st.plan.Nodes[0].Brief != nil {
		t.Fatalf("an empty issue body must not create a brief: %+v", st.plan.Nodes[0].Brief)
	}
}
