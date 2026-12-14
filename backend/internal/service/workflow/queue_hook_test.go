package workflow

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type queueHookSpy struct {
	project domain.ProjectID
	removed []int
	calls   int
}

func (q *queueHookSpy) PlanChanged(_ context.Context, projectID domain.ProjectID, removedIssues []int) {
	q.project, q.removed = projectID, removedIssues
	q.calls++
}

func TestPutPlanTellsTheQueueWhichSubIssuesLeftThePlan(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "n1", SubIssueNumber: 41},
		domain.WorkflowNode{ID: "n2", SubIssueNumber: 42, Position: 1},
		domain.WorkflowNode{ID: "n3", SubIssueNumber: 43, Position: 2},
	)}
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindOrchestrator)}, snaps: map[domain.WorkflowNodeID]Snapshot{}}
	spy := &queueHookSpy{}
	svc := New(Deps{Store: st, Facts: ff, Queue: spy, Clock: func() time.Time { return t0 }})
	if _, err := svc.PutPlan(context.Background(), okPutInput()); err != nil {
		t.Fatal(err)
	}
	if spy.calls != 1 || spy.project != "p1" || !reflect.DeepEqual(spy.removed, []int{43}) {
		t.Fatalf("queue hook = %+v; want p1 with #43 removed", spy)
	}
}
