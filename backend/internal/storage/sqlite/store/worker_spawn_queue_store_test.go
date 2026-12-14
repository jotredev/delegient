package store_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func fullQueuedRequest() domain.QueuedSpawnRequest {
	yes := true
	return domain.QueuedSpawnRequest{
		IssueID: "12", ParentSessionID: "p1-1", TrackerProvider: domain.TrackerProvider("github"), Harness: domain.AgentHarness("codex"),
		Branch: "feat/12-x", BaseBranch: "feat/9-parent", Prompt: "build it", DisplayName: "Build it",
		Model: "gpt-5", Effort: "high", AccountID: "acct", AutoCompactWindow: "500k",
		Mode: domain.SessionMode("chat"), ApprovalMode: domain.PermissionMode("auto"), RequestedOutput: domain.RequestedOutput("artifact"),
		DisplayNameExplicit: true, TerminateOnPRMerge: &yes, EffortOverride: true, FastMode: true, Async: true,
	}
}

func TestQueuedSpawnRoundTripKeepsTheWholeRequest(t *testing.T) {
	ctx := context.Background()
	s, _ := wfSeed(t)
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	in := domain.QueuedSpawn{ProjectID: "p1", IssueNumber: 12, Request: fullQueuedRequest(), Reason: domain.QueueReasonDependencies, WaitingOn: []int{4, 7}, CreatedAt: at}
	got, err := s.EnqueueSpawn(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 {
		t.Fatal("enqueued entry has no id")
	}
	list, err := s.ListQueuedSpawns(ctx, "p1")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	e := list[0]
	if e.ID != got.ID || e.ProjectID != "p1" || e.IssueNumber != 12 || e.Reason != domain.QueueReasonDependencies ||
		!reflect.DeepEqual(e.WaitingOn, []int{4, 7}) || !e.CreatedAt.Equal(at) || !reflect.DeepEqual(e.Request, fullQueuedRequest()) {
		t.Fatalf("entry = %+v", e)
	}
	found, ok, err := s.FindQueuedSpawnByIssue(ctx, "p1", 12)
	if err != nil || !ok || found.ID != got.ID {
		t.Fatalf("find by issue = %+v %t %v", found, ok, err)
	}
	if _, ok, _ := s.FindQueuedSpawnByIssue(ctx, "p1", 13); ok {
		t.Fatal("found an entry for an issue never queued")
	}
}

func TestQueuedSpawnsListOldestFirstAndByProject(t *testing.T) {
	ctx := context.Background()
	s, _ := wfSeed(t)
	seedProject(t, s, "p2")
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	for i, e := range []domain.QueuedSpawn{
		{ProjectID: "p1", Reason: domain.QueueReasonCapacity, Request: domain.QueuedSpawnRequest{DisplayName: "second"}, CreatedAt: at.Add(time.Minute)},
		{ProjectID: "p1", Reason: domain.QueueReasonCapacity, Request: domain.QueuedSpawnRequest{DisplayName: "first"}, CreatedAt: at},
		{ProjectID: "p2", Reason: domain.QueueReasonCapacity, Request: domain.QueuedSpawnRequest{DisplayName: "other"}, CreatedAt: at},
	} {
		if _, err := s.EnqueueSpawn(ctx, e); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	list, err := s.ListQueuedSpawns(ctx, "p1")
	if err != nil || len(list) != 2 || list[0].Request.DisplayName != "first" || list[1].Request.DisplayName != "second" {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if list[0].WaitingOn == nil || len(list[0].WaitingOn) != 0 {
		t.Fatalf("waitingOn = %#v; want an empty list", list[0].WaitingOn)
	}
	projects, err := s.ListQueuedProjects(ctx)
	if err != nil || !reflect.DeepEqual(projects, []domain.ProjectID{"p1", "p2"}) {
		t.Fatalf("projects = %v err=%v", projects, err)
	}
}

func TestQueuedSpawnRejectsTheSameIssueTwice(t *testing.T) {
	ctx := context.Background()
	s, _ := wfSeed(t)
	e := domain.QueuedSpawn{ProjectID: "p1", IssueNumber: 12, Reason: domain.QueueReasonCapacity, CreatedAt: time.Now()}
	if _, err := s.EnqueueSpawn(ctx, e); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnqueueSpawn(ctx, e); err == nil {
		t.Fatal("the same issue was queued twice")
	}
	e.IssueNumber = 0
	for range 2 {
		if _, err := s.EnqueueSpawn(ctx, e); err != nil {
			t.Fatalf("entries without an issue must not collide: %v", err)
		}
	}
}

func TestQueuedSpawnReasonUpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	s, _ := wfSeed(t)
	got, err := s.EnqueueSpawn(ctx, domain.QueuedSpawn{ProjectID: "p1", IssueNumber: 5, Reason: domain.QueueReasonDependencies, WaitingOn: []int{4}, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetQueuedSpawnReason(ctx, got.ID, domain.QueueReasonCapacity, nil); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListQueuedSpawns(ctx, "p1")
	if list[0].Reason != domain.QueueReasonCapacity || len(list[0].WaitingOn) != 0 {
		t.Fatalf("after reason update = %+v", list[0])
	}
	if err := s.SetQueuedSpawnReason(ctx, got.ID, "bogus", nil); err == nil {
		t.Fatal("unknown reason accepted")
	}
	deleted, err := s.DeleteQueuedSpawn(ctx, got.ID)
	if err != nil || !deleted {
		t.Fatalf("delete = %t %v", deleted, err)
	}
	if deleted, _ := s.DeleteQueuedSpawn(ctx, got.ID); deleted {
		t.Fatal("deleted the same entry twice")
	}
	if list, _ := s.ListQueuedSpawns(ctx, "p1"); len(list) != 0 {
		t.Fatalf("list after delete = %+v", list)
	}
}
