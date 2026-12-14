package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// ListActiveWorkflowPlans returns every plan that is not integrated or
// abandoned, across all projects. The tracker reconciles them at daemon start.
func (s *Store) ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error) {
	rows, err := s.qr.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active workflow plans: %w", err)
	}
	out := make([]domain.WorkflowPlan, 0, len(rows))
	for _, row := range rows {
		plan, err := loadWorkflowPlan(ctx, s.qr, row)
		if err != nil {
			return nil, err
		}
		out = append(out, plan)
	}
	return out, nil
}

// TransitionReviewerSegment keeps the reviewer lane of a node in step with the
// reviewer's state. An empty state closes the open reviewer segment. The same
// state and subject leave the open segment untouched, so the call is idempotent
// and writes nothing when nothing changed.
func (s *Store) TransitionReviewerSegment(ctx context.Context, nodeID domain.WorkflowNodeID, subjectID, state string, at time.Time) error {
	at = at.UTC()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.txQueries(tx)
	node, err := q.GetWorkflowNode(ctx, string(nodeID))
	if err != nil {
		return fmt.Errorf("get workflow node %s: %w", nodeID, err)
	}
	open, err := q.GetOpenWorkflowSegment(ctx, gen.GetOpenWorkflowSegmentParams{NodeID: string(nodeID), SubjectKind: domain.SegmentSubjectReviewer})
	hasOpen := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("get open reviewer segment: %w", err)
	}
	if hasOpen && open.State == state && open.SubjectID == subjectID {
		return nil
	}
	if !hasOpen && state == "" {
		return nil
	}
	start := at
	if hasOpen {
		if start.Before(open.StartedAt) {
			start = open.StartedAt.UTC()
		}
		if err := q.CloseWorkflowSegment(ctx, gen.CloseWorkflowSegmentParams{EndedAt: sql.NullTime{Time: start, Valid: true}, ID: open.ID}); err != nil {
			return fmt.Errorf("close reviewer segment: %w", err)
		}
	}
	if state != "" {
		if err := q.InsertWorkflowSegment(ctx, gen.InsertWorkflowSegmentParams{
			PlanID: node.PlanID, NodeID: node.ID, SubjectKind: domain.SegmentSubjectReviewer, SubjectID: subjectID, State: state, StartedAt: start,
		}); err != nil {
			return fmt.Errorf("open reviewer segment: %w", err)
		}
	}
	return tx.Commit()
}
