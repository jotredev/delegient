package workerqueue

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
)

// ErrEntryNotFound means the project has no queued entry with that id.
var ErrEntryNotFound = errors.New("queued worker spawn not found")

// ErrEntryStarting means the entry is already being started and stays until its
// session exists or the start fails.
var ErrEntryStarting = errors.New("queued worker spawn is already starting")

// QueueEntry is a queued spawn with its place in the queue and what it would
// start with now.
type QueueEntry struct {
	domain.QueuedSpawn
	Position int
	Preview  sessionmanager.WorkerStartPreview
}

// QueueView is a project's worker places and its queue, oldest first.
type QueueView struct {
	Capacity Capacity
	Entries  []QueueEntry
}

// List returns the project's places and queued spawns.
func (s *Service) List(ctx context.Context, projectID domain.ProjectID) (QueueView, error) {
	cfg, _, err := s.d.Projects.ProjectConfig(ctx, projectID)
	if err != nil {
		return QueueView{}, err
	}
	capacity, err := s.Capacity(ctx, projectID)
	if err != nil {
		return QueueView{}, err
	}
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		return QueueView{}, err
	}
	view := QueueView{Capacity: capacity, Entries: make([]QueueEntry, 0, len(entries))}
	// Read once: every preview matches its base against the same plans.
	var plans []domain.WorkflowPlan
	if s.d.Dependencies != nil && slices.ContainsFunc(entries, func(e domain.QueuedSpawn) bool { return SpawnConfig(e).BaseBranch != "" }) {
		if plans, err = s.d.Dependencies.ActivePlans(ctx); err != nil {
			return QueueView{}, err
		}
	}
	for i, e := range entries {
		spawn := SpawnConfig(e)
		issuePart := domain.IsIssueBranch(plans, projectID, spawn.BaseBranch)
		view.Entries = append(view.Entries, QueueEntry{QueuedSpawn: e, Position: i + 1, Preview: sessionmanager.PreviewWorkerStart(spawn, cfg, issuePart)})
	}
	return view, nil
}

// Remove takes an entry off the project's queue. When the user removes it, the
// orchestrator that asked for it is told not to spawn it again.
func (s *Service) Remove(ctx context.Context, projectID domain.ProjectID, id domain.QueuedSpawnID, byUser bool) error {
	unlock := s.lockProject(projectID)
	entries, err := s.d.Store.ListQueuedSpawns(ctx, projectID)
	if err != nil {
		unlock()
		return err
	}
	var entry domain.QueuedSpawn
	found := false
	for _, e := range entries {
		if e.ID == id {
			entry, found = e, true
			break
		}
	}
	if !found {
		unlock()
		return fmt.Errorf("%w: %d in %s", ErrEntryNotFound, id, projectID)
	}
	// A plan is free to be launched again as soon as its entry is gone, so one
	// already starting keeps it: the start cannot be called back.
	if s.isStarting(id) && domain.IsPlanningRequestID(entry.Request.ClientRequestID) {
		unlock()
		return fmt.Errorf("%w: %d in %s", ErrEntryStarting, id, projectID)
	}
	deleted, err := s.d.Store.DeleteQueuedSpawn(ctx, id)
	unlock()
	if err != nil {
		return err
	}
	if !deleted {
		return fmt.Errorf("%w: %d in %s", ErrEntryNotFound, id, projectID)
	}
	s.d.Log.Info("worker queue: entry removed", "project", projectID, "issue", entry.IssueNumber, "byUser", byUser)
	if byUser {
		s.tellOrchestrator(ctx, entry, removedNotice(entry))
	}
	s.Nudge(projectID)
	return nil
}
