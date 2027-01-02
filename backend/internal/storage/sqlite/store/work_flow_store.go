package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// GetWorkFlow returns what Delegient already did for a pull request.
func (s *Store) GetWorkFlow(ctx context.Context, prURL string) (domain.WorkFlow, bool, error) {
	row, err := s.qr.GetWorkFlow(ctx, prURL)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkFlow{}, false, nil
	}
	if err != nil {
		return domain.WorkFlow{}, false, fmt.Errorf("get work flow %s: %w", prURL, err)
	}
	out := domain.WorkFlow{
		PRURL: row.PRURL, ProjectID: domain.ProjectID(row.ProjectID), SessionID: domain.SessionID(row.SessionID),
		FixHeadSHA: row.FixHeadSha, FixNumber: int(row.FixNumber), FixIssue: int(row.FixIssue),
		CIFixes: int(row.CIFixes), ReadyNotified: row.ReadyNotified != 0, StopKey: row.StopKey,
		MergeAttemptSHA: row.MergeAttemptSha, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal([]byte(row.SentFeedback), &out.SentFeedback); err != nil {
		return domain.WorkFlow{}, false, fmt.Errorf("get work flow %s: sent feedback: %w", prURL, err)
	}
	if row.FixRequestedAt.Valid {
		out.FixRequestedAt = row.FixRequestedAt.Time
	}
	return out, true, nil
}

// SaveWorkFlow records what Delegient did for a pull request.
func (s *Store) SaveWorkFlow(ctx context.Context, f domain.WorkFlow) error {
	sent, err := json.Marshal(f.SentFeedback)
	if err != nil {
		return fmt.Errorf("save work flow %s: sent feedback: %w", f.PRURL, err)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	ready := int64(0)
	if f.ReadyNotified {
		ready = 1
	}
	if err := s.qw.UpsertWorkFlow(ctx, gen.UpsertWorkFlowParams{
		PRURL: f.PRURL, ProjectID: string(f.ProjectID), SessionID: string(f.SessionID),
		SentFeedback: string(sent), FixHeadSha: f.FixHeadSHA, FixNumber: int64(f.FixNumber), FixIssue: int64(f.FixIssue),
		FixRequestedAt: sql.NullTime{Time: f.FixRequestedAt.UTC(), Valid: !f.FixRequestedAt.IsZero()},
		CIFixes:        int64(f.CIFixes), ReadyNotified: ready, StopKey: f.StopKey,
		MergeAttemptSha: f.MergeAttemptSHA, UpdatedAt: f.UpdatedAt.UTC(),
	}); err != nil {
		return fmt.Errorf("save work flow %s: %w", f.PRURL, err)
	}
	return nil
}

// AddDelegientWorkflowNode appends a correction sub-issue to a plan. Adding the
// same sub-issue again does nothing.
func (s *Store) AddDelegientWorkflowNode(ctx context.Context, planID domain.WorkflowPlanID, number int, url, title string) error {
	plan, err := s.GetWorkflowPlan(ctx, planID)
	if err != nil {
		return err
	}
	position := 0
	for _, n := range plan.Nodes {
		if n.SubIssueNumber == number {
			return nil
		}
		position = max(position, n.Position+1)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.txQueries(tx)
	now := plan.UpdatedAt
	if err := q.InsertWorkflowNode(ctx, gen.InsertWorkflowNodeParams{
		ID: uuid.NewString(), PlanID: string(planID), Kind: string(domain.WorkflowNodeWorker), Position: int64(position),
		SubIssueNumber: int64(number), SubIssueURL: url, SubIssueTitle: title, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("add workflow node: %w", err)
	}
	if err := q.MarkWorkflowNodeAddedByDelegient(ctx, gen.MarkWorkflowNodeAddedByDelegientParams{PlanID: string(planID), SubIssueNumber: int64(number)}); err != nil {
		return fmt.Errorf("mark added workflow node: %w", err)
	}
	return tx.Commit()
}
