package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// EnqueueSpawn stores a worker spawn that waits for a place or its
// dependencies. A project queues an issue at most once.
func (s *Store) EnqueueSpawn(ctx context.Context, q domain.QueuedSpawn) (domain.QueuedSpawn, error) {
	if q.ProjectID == "" {
		return domain.QueuedSpawn{}, fmt.Errorf("enqueue spawn: project is required")
	}
	if !q.Reason.Valid() {
		return domain.QueuedSpawn{}, fmt.Errorf("enqueue spawn: unknown reason %q", q.Reason)
	}
	if q.IssueNumber < 0 {
		return domain.QueuedSpawn{}, fmt.Errorf("enqueue spawn: issue number %d is negative", q.IssueNumber)
	}
	request, err := json.Marshal(q.Request)
	if err != nil {
		return domain.QueuedSpawn{}, fmt.Errorf("enqueue spawn: encode request: %w", err)
	}
	waiting, err := encodeWaitingOn(q.WaitingOn)
	if err != nil {
		return domain.QueuedSpawn{}, err
	}
	if q.CreatedAt.IsZero() {
		q.CreatedAt = time.Now()
	}
	q.CreatedAt = q.CreatedAt.UTC()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	id, err := s.qw.InsertQueuedSpawn(ctx, gen.InsertQueuedSpawnParams{
		ProjectID: string(q.ProjectID), IssueNumber: int64(q.IssueNumber), RequestJson: string(request),
		Reason: string(q.Reason), WaitingOnJson: waiting, CreatedAt: q.CreatedAt,
	})
	if err != nil {
		return domain.QueuedSpawn{}, fmt.Errorf("enqueue spawn for %s: %w", q.ProjectID, err)
	}
	q.ID = domain.QueuedSpawnID(id)
	if q.WaitingOn == nil {
		q.WaitingOn = []int{}
	}
	return q, nil
}

// ListQueuedSpawns returns a project's queued spawns, oldest first.
func (s *Store) ListQueuedSpawns(ctx context.Context, projectID domain.ProjectID) ([]domain.QueuedSpawn, error) {
	rows, err := s.qr.ListQueuedSpawns(ctx, string(projectID))
	if err != nil {
		return nil, fmt.Errorf("list queued spawns for %s: %w", projectID, err)
	}
	out := make([]domain.QueuedSpawn, 0, len(rows))
	for _, r := range rows {
		q, err := queuedSpawnFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}

// ListQueuedProjects returns the projects that have queued spawns.
func (s *Store) ListQueuedProjects(ctx context.Context) ([]domain.ProjectID, error) {
	rows, err := s.qr.ListQueuedProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list queued projects: %w", err)
	}
	out := make([]domain.ProjectID, 0, len(rows))
	for _, id := range rows {
		out = append(out, domain.ProjectID(id))
	}
	return out, nil
}

// FindQueuedSpawnByIssue returns the project's queued spawn for an issue.
func (s *Store) FindQueuedSpawnByIssue(ctx context.Context, projectID domain.ProjectID, issueNumber int) (domain.QueuedSpawn, bool, error) {
	if issueNumber <= 0 {
		return domain.QueuedSpawn{}, false, nil
	}
	row, err := s.qr.FindQueuedSpawnByIssue(ctx, gen.FindQueuedSpawnByIssueParams{ProjectID: string(projectID), IssueNumber: int64(issueNumber)})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.QueuedSpawn{}, false, nil
	}
	if err != nil {
		return domain.QueuedSpawn{}, false, fmt.Errorf("find queued spawn for %s #%d: %w", projectID, issueNumber, err)
	}
	q, err := queuedSpawnFromRow(row)
	return q, err == nil, err
}

// SetQueuedSpawnReason records why a queued spawn still waits.
func (s *Store) SetQueuedSpawnReason(ctx context.Context, id domain.QueuedSpawnID, reason domain.QueueReason, waitingOn []int) error {
	if !reason.Valid() {
		return fmt.Errorf("set queued spawn reason: unknown reason %q", reason)
	}
	waiting, err := encodeWaitingOn(waitingOn)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.qw.SetQueuedSpawnReason(ctx, gen.SetQueuedSpawnReasonParams{Reason: string(reason), WaitingOnJson: waiting, ID: int64(id)}); err != nil {
		return fmt.Errorf("set queued spawn %d reason: %w", id, err)
	}
	return nil
}

// DeleteQueuedSpawn removes a queued spawn and reports whether it existed.
func (s *Store) DeleteQueuedSpawn(ctx context.Context, id domain.QueuedSpawnID) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.DeleteQueuedSpawn(ctx, int64(id))
	if err != nil {
		return false, fmt.Errorf("delete queued spawn %d: %w", id, err)
	}
	return n > 0, nil
}

func encodeWaitingOn(waitingOn []int) (string, error) {
	if waitingOn == nil {
		waitingOn = []int{}
	}
	b, err := json.Marshal(waitingOn)
	if err != nil {
		return "", fmt.Errorf("encode waiting-on list: %w", err)
	}
	return string(b), nil
}

func queuedSpawnFromRow(r gen.WorkerSpawnQueue) (domain.QueuedSpawn, error) {
	q := domain.QueuedSpawn{
		ID: domain.QueuedSpawnID(r.ID), ProjectID: domain.ProjectID(r.ProjectID), IssueNumber: int(r.IssueNumber),
		Reason: domain.QueueReason(r.Reason), CreatedAt: r.CreatedAt.UTC(), WaitingOn: []int{},
	}
	if err := json.Unmarshal([]byte(r.RequestJson), &q.Request); err != nil {
		return domain.QueuedSpawn{}, fmt.Errorf("decode queued spawn %d request: %w", r.ID, err)
	}
	if err := json.Unmarshal([]byte(r.WaitingOnJson), &q.WaitingOn); err != nil {
		return domain.QueuedSpawn{}, fmt.Errorf("decode queued spawn %d waiting-on list: %w", r.ID, err)
	}
	if q.WaitingOn == nil {
		q.WaitingOn = []int{}
	}
	return q, nil
}
