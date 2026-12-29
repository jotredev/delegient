package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

var wfNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func wfInput(project string, orchestrator domain.SessionID) domain.WorkflowPlanInput {
	est := int64(600)
	return domain.WorkflowPlanInput{
		ProjectID: domain.ProjectID(project), OrchestratorSessionID: orchestrator, IssueNumber: 19,
		IssueURL: "https://github.com/o/r/issues/19", IssueTitle: "Orchestrator", IssueBranch: "feat/19", DefaultBranch: "main",
		Status: domain.WorkflowPlanRunning,
		Nodes: []domain.WorkflowNodeInput{
			{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 41, SubIssueTitle: "a", Branch: "feat/41", EstimateSeconds: &est},
			{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 42, SubIssueTitle: "b", Branch: "feat/42"},
			{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 43, SubIssueTitle: "c", Branch: "feat/43", DependsOn: []int{41, 42}},
		},
	}
}

func wfSeed(t *testing.T) (*sqlite.Store, domain.SessionRecord) {
	t.Helper()
	s := newTestStore(t)
	seedProject(t, s, "p1")
	rec := sampleRecord("p1")
	rec.Kind = domain.KindOrchestrator
	orch, err := s.CreateSession(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	return s, orch
}

func wfWorker(t *testing.T, s *sqlite.Store, issue string) domain.SessionRecord {
	t.Helper()
	rec := sampleRecord("p1")
	rec.IssueID = domain.IssueID(issue)
	w, err := s.CreateSession(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func wfEventCount(t *testing.T, s *sqlite.Store) int {
	t.Helper()
	evs, err := s.EventsAfter(context.Background(), 0, 10000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		var p map[string]any
		if json.Unmarshal(e.Payload, &p) == nil && p["kind"] == "workflow_plan" {
			n++
		}
	}
	return n
}

func TestUpsertWorkflowPlanRoundTrip(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetWorkflowPlan(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan, got) {
		t.Fatalf("round trip differs:\n%+v\n%+v", plan, got)
	}
	if len(got.Nodes) != 3 || got.Nodes[2].SubIssueNumber != 43 {
		t.Fatalf("nodes = %+v", got.Nodes)
	}
	c := got.Nodes[2]
	if len(c.DependsOn) != 2 || c.DependsOn[0] != got.Nodes[0].ID || c.DependsOn[1] != got.Nodes[1].ID {
		t.Fatalf("deps not ordered by position: %v", c.DependsOn)
	}
	byOrch, err := s.GetWorkflowPlanByOrchestrator(ctx, orch.ID)
	if err != nil || byOrch.ID != plan.ID {
		t.Fatalf("by orchestrator = %v, %v", byOrch.ID, err)
	}
	list, err := s.ListWorkflowPlans(ctx, "p1")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %d, %v", len(list), err)
	}
	if _, err := s.GetWorkflowPlan(ctx, "missing"); !errors.Is(err, domain.ErrWorkflowPlanNotFound) {
		t.Fatalf("missing plan err = %v", err)
	}
}

func TestUpsertWorkflowPlanIdempotentKeepsBinding(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	first, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	if err != nil {
		t.Fatal(err)
	}
	worker := wfWorker(t, s, "#41")
	if ok, err := s.BindNodeWorker(ctx, first.Nodes[0].ID, worker.ID, wfNow); err != nil || !ok {
		t.Fatalf("bind = %v, %v", ok, err)
	}
	if ok, _ := s.BindNodeWorker(ctx, first.Nodes[0].ID, worker.ID, wfNow); ok {
		t.Fatal("second bind of a bound node must be a no-op")
	}
	in := wfInput("p1", orch.ID)
	newEst := int64(900)
	in.Nodes[0].EstimateSeconds = &newEst
	second, err := s.UpsertWorkflowPlan(ctx, in, wfNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Nodes[0].ID != first.Nodes[0].ID {
		t.Fatal("plan and node ids must be stable")
	}
	if second.Nodes[0].WorkerSessionID != worker.ID {
		t.Fatalf("binding lost: %q", second.Nodes[0].WorkerSessionID)
	}
	if e := second.Nodes[0].EstimateSeconds; e == nil || *e != 900 {
		t.Fatalf("estimate = %v", e)
	}
	node, ok, err := s.FindNodeByWorker(ctx, worker.ID)
	if err != nil || !ok || node.ID != first.Nodes[0].ID {
		t.Fatalf("find by worker = %+v %v %v", node, ok, err)
	}
	active, err := s.ListActiveNodesForProject(ctx, "p1")
	if err != nil || len(active) != 3 {
		t.Fatalf("active = %d, %v", len(active), err)
	}
}

func TestUpsertWorkflowPlanRemoveBoundNodeConflicts(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	first, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	worker := wfWorker(t, s, "#42")
	if _, err := s.BindNodeWorker(ctx, first.Nodes[1].ID, worker.ID, wfNow); err != nil {
		t.Fatal(err)
	}
	in := wfInput("p1", orch.ID)
	in.Nodes = []domain.WorkflowNodeInput{in.Nodes[0]}
	if _, err := s.UpsertWorkflowPlan(ctx, in, wfNow); !errors.Is(err, domain.ErrWorkflowNodeInUse) {
		t.Fatalf("err = %v, want ErrWorkflowNodeInUse", err)
	}
	got, _ := s.GetWorkflowPlan(ctx, first.ID)
	if len(got.Nodes) != 3 {
		t.Fatalf("a refused update must change nothing, nodes = %d", len(got.Nodes))
	}
	// A node with only recorded time is also protected.
	if _, err := s.TransitionNodeSegment(ctx, first.Nodes[0].ID, "worker", "", "queued", wfNow, "f1"); err != nil {
		t.Fatal(err)
	}
	in2 := wfInput("p1", orch.ID)
	in2.Nodes = in2.Nodes[1:]
	in2.Nodes[1].DependsOn = []int{42}
	if _, err := s.UpsertWorkflowPlan(ctx, in2, wfNow); !errors.Is(err, domain.ErrWorkflowNodeInUse) {
		t.Fatalf("segment-bearing node removal err = %v", err)
	}
	// An untouched node can be removed.
	in3 := wfInput("p1", orch.ID)
	in3.Nodes = in3.Nodes[:2]
	if plan, err := s.UpsertWorkflowPlan(ctx, in3, wfNow); err != nil || len(plan.Nodes) != 2 {
		t.Fatalf("remove unused: %v %v", plan.Nodes, err)
	}
}

func TestUpsertWorkflowPlanRejectsCycle(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	in := wfInput("p1", orch.ID)
	in.Nodes = []domain.WorkflowNodeInput{
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 1, DependsOn: []int{2}},
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 2, DependsOn: []int{1}},
	}
	if _, err := s.UpsertWorkflowPlan(ctx, in, wfNow); !errors.Is(err, domain.ErrWorkflowPlanInvalid) {
		t.Fatalf("err = %v", err)
	}
	list, _ := s.ListWorkflowPlans(ctx, "p1")
	if len(list) != 0 || wfEventCount(t, s) != 0 {
		t.Fatalf("nothing may be persisted: plans=%d", len(list))
	}
}

func TestWorkflowPlanSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	s := sqlitetest.MustOpenAt(t, dir)
	seedProject(t, s, "p1")
	rec := sampleRecord("p1")
	rec.Kind = domain.KindOrchestrator
	orch, err := s.CreateSession(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.UpsertWorkflowPlan(context.Background(), wfInput("p1", orch.ID), wfNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransitionNodeSegment(context.Background(), plan.Nodes[0].ID, "worker", "", "working", wfNow, "f1"); err != nil {
		t.Fatal(err)
	}
	before, _ := s.ListWorkflowSegments(context.Background(), plan.ID)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	re, err := sqlite.OpenPreMigrated(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = re.Close() })
	got, err := re.GetWorkflowPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := plan, error(nil)
	want.Nodes[0].Fingerprint = "f1"
	got.Nodes[0].UpdatedAt, want.Nodes[0].UpdatedAt = time.Time{}, time.Time{}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("plan differs after reopen:\n%+v\n%+v", want, got)
	}
	after, _ := re.ListWorkflowSegments(context.Background(), plan.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("segments differ after reopen:\n%+v\n%+v", before, after)
	}
}

func TestSessionDeleteKeepsNode(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	worker := wfWorker(t, s, "#41")
	if _, err := s.BindNodeWorker(ctx, plan.Nodes[0].ID, worker.ID, wfNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransitionNodeSegment(ctx, plan.Nodes[0].ID, "worker", string(worker.ID), "working", wfNow, "f1"); err != nil {
		t.Fatal(err)
	}
	worker.IsTerminated = true
	if err := s.UpdateSession(ctx, worker); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.DeleteTerminatedSession(ctx, worker.ID); err != nil || !ok {
		t.Fatalf("delete session: %v %v", ok, err)
	}
	got, err := s.GetWorkflowPlan(ctx, plan.ID)
	if err != nil || len(got.Nodes) != 3 {
		t.Fatalf("node must remain: %v %v", got.Nodes, err)
	}
	if got.Nodes[0].WorkerSessionID != "" {
		t.Fatalf("worker id = %q, want empty", got.Nodes[0].WorkerSessionID)
	}
	if segs, _ := s.ListWorkflowSegments(ctx, plan.ID); len(segs) != 1 {
		t.Fatalf("segments must survive, got %d", len(segs))
	}
}

func TestWorkflowPlanInsertEmitsCDC(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := s.EventsAfter(ctx, 0, 1000)
	found := 0
	for _, e := range evs {
		var p map[string]any
		if json.Unmarshal(e.Payload, &p) != nil || p["kind"] != "workflow_plan" {
			continue
		}
		found++
		if e.Type != "session_updated" || p["planId"] != string(plan.ID) || p["projectId"] != "p1" || p["issueNumber"] != float64(19) {
			t.Fatalf("bad event %+v payload %v", e, p)
		}
		if e.SessionID != string(orch.ID) {
			t.Fatalf("session id = %q, want orchestrator %q", e.SessionID, orch.ID)
		}
	}
	if found == 0 {
		t.Fatal("no workflow_plan change event")
	}
}

func TestWorkflowNodeBindEmitsCDC(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	worker := wfWorker(t, s, "#41")
	before := wfEventCount(t, s)
	if _, err := s.BindNodeWorker(ctx, plan.Nodes[0].ID, worker.ID, wfNow); err != nil {
		t.Fatal(err)
	}
	if got := wfEventCount(t, s); got != before+1 {
		t.Fatalf("events %d -> %d, want +1", before, got)
	}
}

func TestNoCDCWhenNodeUnchanged(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	if _, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow); err != nil {
		t.Fatal(err)
	}
	before := wfEventCount(t, s)
	if _, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := wfEventCount(t, s); got != before {
		t.Fatalf("identical re-upsert emitted %d events", got-before)
	}
}

func TestTransitionOpensThenClosesSegment(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	if ch, err := s.TransitionNodeSegment(ctx, id, "worker", "", "queued", wfNow, "f1"); err != nil || !ch {
		t.Fatalf("first = %v %v", ch, err)
	}
	if ch, err := s.TransitionNodeSegment(ctx, id, "worker", "w1", "working", wfNow.Add(time.Minute), "f2"); err != nil || !ch {
		t.Fatalf("second = %v %v", ch, err)
	}
	segs, _ := s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 2 || segs[0].State != "queued" || segs[0].EndedAt == nil || !segs[0].EndedAt.Equal(wfNow.Add(time.Minute)) {
		t.Fatalf("first segment not closed at the transition: %+v", segs)
	}
	if segs[1].State != "working" || segs[1].EndedAt != nil || segs[1].SubjectID != "w1" {
		t.Fatalf("second segment must be open: %+v", segs[1])
	}
	if err := s.CloseOpenSegments(ctx, id, wfNow.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	segs, _ = s.ListWorkflowSegments(ctx, plan.ID)
	if segs[1].EndedAt == nil || !segs[1].EndedAt.Equal(wfNow.Add(2*time.Minute)) {
		t.Fatalf("CloseOpenSegments: %+v", segs[1])
	}
}

func TestTransitionSameFingerprintWritesNothing(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	if _, err := s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow, "f1"); err != nil {
		t.Fatal(err)
	}
	before := wfEventCount(t, s)
	for i := 0; i < 50; i++ {
		ch, err := s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow.Add(time.Duration(i)*time.Second), "f1")
		if err != nil || ch {
			t.Fatalf("iteration %d changed=%v err=%v", i, ch, err)
		}
	}
	if got := wfEventCount(t, s); got != before {
		t.Fatalf("unchanged fingerprint emitted %d events", got-before)
	}
	segs, _ := s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 1 {
		t.Fatalf("segments = %d", len(segs))
	}
}

func TestTransitionSameStateNewFingerprintKeepsSegment(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	_, _ = s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow, "f1")
	before := wfEventCount(t, s)
	if ch, err := s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow.Add(time.Minute), "f2"); err != nil || !ch {
		t.Fatalf("changed=%v err=%v", ch, err)
	}
	segs, _ := s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 1 || segs[0].EndedAt != nil {
		t.Fatalf("segments = %+v", segs)
	}
	if got := wfEventCount(t, s); got != before+1 {
		t.Fatalf("events %d -> %d, want +1 (fingerprint changed)", before, got)
	}
}

func TestTransitionClampsBackwardsTime(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	_, _ = s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow, "f1")
	_, _ = s.TransitionNodeSegment(ctx, id, "worker", "", "waiting_ci", wfNow.Add(-time.Hour), "f2")
	segs, _ := s.ListWorkflowSegments(ctx, plan.ID)
	if len(segs) != 2 || segs[0].EndedAt == nil || segs[0].EndedAt.Before(segs[0].StartedAt) || segs[1].StartedAt.Before(segs[0].StartedAt) {
		t.Fatalf("backwards event must clamp: %+v", segs)
	}
}

func TestOnlyOneOpenSegmentPerNode(t *testing.T) {
	dir := t.TempDir()
	s := sqlitetest.MustOpenAt(t, dir)
	seedProject(t, s, "p1")
	rec := sampleRecord("p1")
	rec.Kind = domain.KindOrchestrator
	orch, err := s.CreateSession(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "delegient.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	plan, _ := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow)
	id := plan.Nodes[0].ID
	_, _ = s.TransitionNodeSegment(ctx, id, "worker", "", "working", wfNow, "f1")
	_, err = raw.ExecContext(ctx, `INSERT INTO workflow_time_segments (plan_id, node_id, subject_kind, subject_id, state, started_at) VALUES (?, ?, 'worker', '', 'queued', ?)`, string(plan.ID), string(id), wfNow)
	if err == nil {
		t.Fatal("a second open segment for the same node and subject must fail")
	}
	if _, err = raw.ExecContext(ctx, `INSERT INTO workflow_time_segments (plan_id, node_id, subject_kind, subject_id, state, started_at) VALUES (?, ?, 'reviewer', '', 'reviewing', ?)`, string(plan.ID), string(id), wfNow); err != nil {
		t.Fatalf("reviewer lane is independent: %v", err)
	}
}

func TestUpsertWorkflowPlanResendKeepsSegmentsAndBrief(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	in := wfInput("p1", orch.ID)
	in.Nodes[0].Brief = &domain.WorkflowNodeBrief{Body: "## Goal\nx", PlannedFiles: []string{"a.go"}}
	first, err := s.UpsertWorkflowPlan(ctx, in, wfNow)
	if err != nil {
		t.Fatal(err)
	}
	id := first.Nodes[0].ID
	if _, err := s.TransitionNodeSegment(ctx, id, "worker", "w1", "working", wfNow, "f1"); err != nil {
		t.Fatal(err)
	}
	before, err := s.ListWorkflowSegments(ctx, first.ID)
	if err != nil || len(before) != 1 {
		t.Fatalf("segments before = %d, %v", len(before), err)
	}

	// Resend the plan with a new sub-issue and a changed dependency; the first
	// node sends no brief, so its stored one stays.
	again := wfInput("p1", orch.ID)
	again.Nodes[2].DependsOn = []int{41}
	again.Nodes = append(again.Nodes, domain.WorkflowNodeInput{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 44, SubIssueTitle: "d", Branch: "feat/44"})
	second, err := s.UpsertWorkflowPlan(ctx, again, wfNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Nodes[0].ID != id || len(second.Nodes) != 4 {
		t.Fatalf("plan not updated in place: %+v", second)
	}
	after, err := s.ListWorkflowSegments(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("time segments changed by a resend:\nbefore=%+v\nafter=%+v", before, after)
	}
	if b := second.Nodes[0].Brief; b == nil || b.Body != "## Goal\nx" || len(b.PlannedFiles) != 1 {
		t.Fatalf("stored brief lost on resend: %+v", b)
	}
}

func TestUpsertWorkflowPlanPlannedAgent(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	in := wfInput("p1", orch.ID)
	in.Nodes[0].PlannedAgent, in.Nodes[0].PlannedModel, in.Nodes[0].PlannedEffort = "codex", "gpt-5", "high"
	first, err := s.UpsertWorkflowPlan(ctx, in, wfNow)
	if err != nil {
		t.Fatal(err)
	}
	if n := first.Nodes[0]; n.PlannedAgent != "codex" || n.PlannedModel != "gpt-5" || n.PlannedEffort != "high" {
		t.Fatalf("planned values = %+v", n)
	}
	if n := first.Nodes[1]; n.PlannedAgent != "" || n.PlannedModel != "" || n.PlannedEffort != "" {
		t.Fatalf("a node without a plan stays empty: %+v", n)
	}
	// A resend that omits them keeps them.
	kept, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", orch.ID), wfNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if kept.Nodes[0].PlannedAgent != "codex" || kept.Nodes[0].PlannedModel != "gpt-5" {
		t.Fatalf("resend without values must keep them: %+v", kept.Nodes[0])
	}
	// A resend that sends them updates them.
	upd := wfInput("p1", orch.ID)
	upd.Nodes[0].PlannedAgent, upd.Nodes[0].PlannedModel = "claude-code", "opus"
	got, err := s.UpsertWorkflowPlan(ctx, upd, wfNow.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if n := got.Nodes[0]; n.PlannedAgent != "claude-code" || n.PlannedModel != "opus" || n.PlannedEffort != "" {
		t.Fatalf("resend must update: %+v", n)
	}
}

func TestSetNodeBriefBodyIfEmpty(t *testing.T) {
	s, orch := wfSeed(t)
	ctx := context.Background()
	in := wfInput("p1", orch.ID)
	in.Nodes[1].Brief = &domain.WorkflowNodeBrief{Body: "explicit"}
	in.Nodes[2].Brief = &domain.WorkflowNodeBrief{Criteria: []domain.WorkflowCriterion{{Text: "c"}}, PlannedFiles: []string{"f.go"}}
	plan, err := s.UpsertWorkflowPlan(ctx, in, wfNow)
	if err != nil {
		t.Fatal(err)
	}
	// No brief row yet: written.
	if ok, err := s.SetNodeBriefBodyIfEmpty(ctx, plan.Nodes[0].ID, "fetched", wfNow); err != nil || !ok {
		t.Fatalf("empty node = %v, %v", ok, err)
	}
	// An explicit body is never replaced.
	if ok, err := s.SetNodeBriefBodyIfEmpty(ctx, plan.Nodes[1].ID, "fetched", wfNow); err != nil || ok {
		t.Fatalf("explicit body = %v, %v", ok, err)
	}
	// A brief with criteria and files but no body gets the body and keeps the rest.
	if ok, err := s.SetNodeBriefBodyIfEmpty(ctx, plan.Nodes[2].ID, "fetched", wfNow); err != nil || !ok {
		t.Fatalf("criteria-only brief = %v, %v", ok, err)
	}
	got, err := s.GetWorkflowPlan(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Nodes[0].Brief.Body != "fetched" || got.Nodes[1].Brief.Body != "explicit" {
		t.Fatalf("bodies = %q, %q", got.Nodes[0].Brief.Body, got.Nodes[1].Brief.Body)
	}
	if b := got.Nodes[2].Brief; b.Body != "fetched" || len(b.Criteria) != 1 || len(b.PlannedFiles) != 1 {
		t.Fatalf("criteria and files must stay: %+v", b)
	}
	// Written once: a second fetch is a no-op.
	if ok, _ := s.SetNodeBriefBodyIfEmpty(ctx, plan.Nodes[0].ID, "again", wfNow); ok {
		t.Fatal("a stored body must not be replaced")
	}
}

func TestUpsertWorkflowPlanRefusesAnIssueAnotherLiveOrchestratorOwns(t *testing.T) {
	ctx := context.Background()
	s, first := wfSeed(t)
	rec := sampleRecord("p1")
	rec.Kind = domain.KindOrchestrator
	second, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", first.ID), wfNow); err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertWorkflowPlan(ctx, wfInput("p1", second.ID), wfNow)
	var owned *domain.WorkflowIssueOwnedError
	if !errors.As(err, &owned) || owned.Owner != first.ID {
		t.Fatalf("err = %v, want the issue owned by %s", err, first.ID)
	}
	first.IsTerminated = true
	if err := s.UpdateSession(ctx, first); err != nil {
		t.Fatal(err)
	}
	plan, err := s.UpsertWorkflowPlan(ctx, wfInput("p1", second.ID), wfNow)
	if err != nil || plan.OrchestratorSessionID != second.ID {
		t.Fatalf("takeover: owner = %q, err = %v", plan.OrchestratorSessionID, err)
	}
}
