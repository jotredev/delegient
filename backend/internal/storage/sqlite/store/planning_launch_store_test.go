package store_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// A plan's own worker has nobody to report to. Only that one is held back: an
// orchestrator's workers, loose ones and look-alike request ids are delivered.
func TestPendingReportsSkipOnlyAPlansOwnWorker(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "ao")
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	orchestrator := sampleRecord("ao")
	orchestrator.Kind = domain.KindOrchestrator
	boss, err := s.CreateSession(ctx, orchestrator)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, worker := range []struct {
		name, requestID string
		parent          domain.SessionID
		delivered       bool
	}{
		{name: "plan", requestID: "planning:ao:r1"},
		{name: "plan_given_an_orchestrator", requestID: "planning:ao:r2", parent: boss.ID, delivered: true},
		{name: "orchestrators", parent: boss.ID, delivered: true},
		{name: "loose", delivered: true},
		{name: "loose_with_request", requestID: "draft-1", delivered: true},
		{name: "look_alike", requestID: "Planning:mine", delivered: true},
	} {
		rec := sampleRecord("ao")
		rec.ClientRequestID, rec.OrchestratorSessionID = worker.requestID, worker.parent
		session, err := s.CreateSession(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateReport(ctx, domain.ReportRecord{
			ID: "rpt_" + worker.name, SessionID: session.ID, ProjectID: "ao", State: domain.ReportDone, Note: "done",
			CreatedAt: at, DeliveryState: domain.ReportPending, AvailableAt: at, SettlementDeadline: at, RepeatCount: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if worker.delivered {
			want = append(want, "rpt_"+worker.name)
		}
	}
	slices.Sort(want)
	check := func(name string, reports []domain.ReportRecord, err error) {
		t.Helper()
		var got []string
		for _, report := range reports {
			got = append(got, report.ID)
		}
		slices.Sort(got)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s = %v, %v; want %v", name, got, err, want)
		}
	}
	scheduled, err := s.ListPendingReportSchedule(ctx, 20)
	check("schedule", scheduled, err)
	done, err := s.ListPendingReportsOfDoneProjects(ctx)
	check("done projects", done, err)
	batch, err := s.ClaimPendingReportBatch(ctx, "ao", "token", at.Add(time.Hour), func(domain.SessionID) bool { return true })
	check("project batch", batch, err)
}

// The wall learns of a worker entering or leaving the queue from these events.
func TestAPlansQueueEntryAnnouncesItsPlan(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "ao")
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	if err := s.CreatePlanningIdea(ctx, domain.PlanningIdea{
		ID: "idea-1", ProjectID: "ao", Title: "Alpha", Body: "a", Locale: "en", Version: 1,
		Author: domain.PlanningAuthorUser, CreatedAt: at, UpdatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPlanningLaunch(ctx, domain.PlanningLaunch{
		ID: "launch-1", IdeaID: "idea-1", Target: domain.PlanningTargetWorker, RequestID: "r1", CreatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	var seen int64
	announced := func() int {
		t.Helper()
		events, err := s.EventsAfter(ctx, seen, 100)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, event := range events {
			seen = event.Seq
			if strings.Contains(string(event.Payload), `"ideaId":"idea-1"`) {
				n++
			}
		}
		return n
	}
	announced()
	enqueue := func(requestID string) domain.QueuedSpawn {
		t.Helper()
		entry, err := s.EnqueueSpawn(ctx, domain.QueuedSpawn{
			ProjectID: "ao", Reason: domain.QueueReasonCapacity, CreatedAt: at,
			Request: domain.QueuedSpawnRequest{ClientRequestID: requestID},
		})
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	entry := enqueue("planning:ao:r1")
	if got := announced(); got != 1 {
		t.Fatalf("events on entering = %d", got)
	}
	if _, err := s.DeleteQueuedSpawn(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := announced(); got != 1 {
		t.Fatalf("events on leaving = %d", got)
	}
	other := enqueue("draft-1")
	if _, err := s.DeleteQueuedSpawn(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if got := announced(); got != 0 {
		t.Fatalf("events for another task = %d", got)
	}
}
