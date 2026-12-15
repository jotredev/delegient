package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
)

// spawnOnlySessions implements only Spawn; any other call panics.
type spawnOnlySessions struct {
	SessionService
	spawned int
}

func (s *spawnOnlySessions) Spawn(_ context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error) {
	s.spawned++
	sess := domain.Session{Status: domain.StatusWorking}
	sess.ID, sess.ProjectID, sess.Kind, sess.IssueID = "p-9", cfg.ProjectID, cfg.Kind, cfg.IssueID
	return sess, 0, 0, nil
}

type fakeAdmission struct {
	got      workerqueue.AdmitInput
	ticket   workerqueue.Ticket
	released bool
}

func (f *fakeAdmission) Admit(_ context.Context, in workerqueue.AdmitInput) (workerqueue.Ticket, error) {
	f.got = in
	t := f.ticket
	if !t.Queued {
		t.Release = func() { f.released = true }
	}
	return t, nil
}

func postSpawn(t *testing.T, c *SessionsController, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	r := chi.NewRouter()
	c.Register(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestSpawnPastTheLimitAnswersQueuedWithoutASession(t *testing.T) {
	svc := &spawnOnlySessions{}
	queue := &fakeAdmission{ticket: workerqueue.Ticket{
		Queued:   true,
		Entry:    domain.QueuedSpawn{ID: 7, ProjectID: "p", IssueNumber: 12, Reason: domain.QueueReasonCapacity, WaitingOn: []int{}, CreatedAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), Request: domain.QueuedSpawnRequest{DisplayName: "Build it", ParentSessionID: "p-orch"}},
		Position: 2,
		Capacity: workerqueue.Capacity{Active: 3, Limit: 3},
	}}
	c := &SessionsController{Svc: svc, Queue: queue}
	rec, out := postSpawn(t, c, `{"projectId":"p","issueId":"12","parentSessionId":"p-orch","displayName":"Build it","prompt":"go","baseBranch":"feat/9"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	if svc.spawned != 0 || out["session"] != nil {
		t.Fatalf("a queued spawn started a session: %s", rec.Body)
	}
	q, _ := out["queued"].(map[string]any)
	if q["id"] != float64(7) || q["reason"] != "capacity" || q["position"] != float64(2) || q["active"] != float64(3) || q["limit"] != float64(3) || q["issueNumber"] != float64(12) || q["displayName"] != "Build it" || q["requestedBy"] != "p-orch" {
		t.Fatalf("queued = %v", q)
	}
	if queue.got.IssueNumber != 12 || queue.got.ParentSessionID != "p-orch" || queue.got.Kind != domain.KindWorker || queue.got.Request.BaseBranch != "feat/9" || queue.got.Request.Prompt != "go" {
		t.Fatalf("admission input = %+v", queue.got)
	}
}

func TestSpawnWithAPlaceStartsAndReleasesTheReservation(t *testing.T) {
	svc := &spawnOnlySessions{}
	queue := &fakeAdmission{}
	c := &SessionsController{Svc: svc, Queue: queue}
	rec, _ := postSpawn(t, c, `{"projectId":"p","whenFull":"queue","prompt":"go","clientRequestId":"cid-1"}`)
	if rec.Code != http.StatusCreated || svc.spawned != 1 || !queue.released || !queue.got.WantsQueue {
		t.Fatalf("status=%d spawned=%d released=%t wants=%t", rec.Code, svc.spawned, queue.released, queue.got.WantsQueue)
	}
	if queue.got.Request.ClientRequestID != "cid-1" || queue.got.Request.ClientRequestHash == "" {
		t.Fatalf("admission lost the client request: %+v", queue.got.Request)
	}
}

func TestSpawnRejectsAnUnknownWhenFull(t *testing.T) {
	c := &SessionsController{Svc: &spawnOnlySessions{}, Queue: &fakeAdmission{}}
	if rec, _ := postSpawn(t, c, `{"projectId":"p","whenFull":"later"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestSpawnAdmissionKeepsTheTaskType(t *testing.T) {
	queue := &fakeAdmission{ticket: workerqueue.Ticket{Queued: true, Entry: domain.QueuedSpawn{ID: 8, ProjectID: "p", WaitingOn: []int{}}}}
	c := &SessionsController{Svc: &spawnOnlySessions{}, Queue: queue}
	rec, _ := postSpawn(t, c, `{"projectId":"p","whenFull":"queue","prompt":"go","taskType":"fix"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	if queue.got.Request.TaskType != domain.TaskTypeFix {
		t.Fatalf("queued request task type = %q, want fix", queue.got.Request.TaskType)
	}
}
