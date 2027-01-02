package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func nullInt(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func intPtr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func timePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}

func wfNullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

func equalInt64Ptr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func workflowPlanFromRow(r gen.WorkflowPlan) domain.WorkflowPlan {
	return domain.WorkflowPlan{
		ID:                    domain.WorkflowPlanID(r.ID),
		ProjectID:             domain.ProjectID(r.ProjectID),
		OrchestratorSessionID: domain.SessionID(r.OrchestratorSessionID.String),
		IssueNumber:           int(r.IssueNumber),
		IssueURL:              r.IssueURL,
		IssueTitle:            r.IssueTitle,
		IssueBranch:           r.IssueBranch,
		DefaultBranch:         r.DefaultBranch,
		FinalPRURL:            r.FinalPRURL,
		Status:                domain.WorkflowPlanStatus(r.Status),
		EstimateSeconds:       intPtr(r.EstimateSeconds),
		StartedAt:             timePtr(r.StartedAt),
		FinishedAt:            timePtr(r.FinishedAt),
		CreatedAt:             r.CreatedAt.UTC(),
		UpdatedAt:             r.UpdatedAt.UTC(),
	}
}

func workflowNodeFromRow(r gen.WorkflowNode) domain.WorkflowNode {
	return domain.WorkflowNode{
		ID:              domain.WorkflowNodeID(r.ID),
		PlanID:          domain.WorkflowPlanID(r.PlanID),
		Kind:            domain.WorkflowNodeKind(r.Kind),
		Position:        int(r.Position),
		SubIssueNumber:  int(r.SubIssueNumber),
		SubIssueURL:     r.SubIssueURL,
		SubIssueTitle:   r.SubIssueTitle,
		Branch:          r.Branch,
		WorkerSessionID: domain.SessionID(r.WorkerSessionID.String),
		EstimateSeconds: intPtr(r.EstimateSeconds),
		Fingerprint:     r.Fingerprint,
		CreatedAt:       r.CreatedAt.UTC(),
		UpdatedAt:       r.UpdatedAt.UTC(),

		AddedByDelegient: r.AddedByDelegient != 0,
	}
}

func workflowSegmentFromRow(r gen.WorkflowTimeSegment) domain.WorkflowSegment {
	return domain.WorkflowSegment{
		ID:          r.ID,
		PlanID:      domain.WorkflowPlanID(r.PlanID),
		NodeID:      domain.WorkflowNodeID(r.NodeID),
		SubjectKind: r.SubjectKind,
		SubjectID:   r.SubjectID,
		State:       r.State,
		StartedAt:   r.StartedAt.UTC(),
		EndedAt:     timePtr(r.EndedAt),
	}
}

// loadWorkflowPlan fills a plan's nodes and dependency lists.
func loadWorkflowPlan(ctx context.Context, q *gen.Queries, row gen.WorkflowPlan) (domain.WorkflowPlan, error) {
	plan := workflowPlanFromRow(row)
	nodes, err := q.ListWorkflowNodesByPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list workflow nodes for plan %s: %w", row.ID, err)
	}
	deps, err := q.ListWorkflowDepsByPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list workflow deps for plan %s: %w", row.ID, err)
	}
	byNode := map[string][]domain.WorkflowNodeID{}
	for _, d := range deps {
		byNode[d.NodeID] = append(byNode[d.NodeID], domain.WorkflowNodeID(d.DependsOnNodeID))
	}
	briefs, err := loadNodeBriefs(ctx, q, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, err
	}
	plannedRows, err := q.ListWorkflowNodePlannedAgentsByPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list workflow planned agents for plan %s: %w", row.ID, err)
	}
	planned := make(map[string]gen.WorkflowNodePlannedAgent, len(plannedRows))
	for _, r := range plannedRows {
		planned[r.NodeID] = r
	}
	position := map[domain.WorkflowNodeID]int{}
	plan.Nodes = make([]domain.WorkflowNode, 0, len(nodes))
	for _, n := range nodes {
		node := workflowNodeFromRow(n)
		node.Brief = briefs[node.ID]
		if p, ok := planned[string(node.ID)]; ok {
			node.PlannedAgent, node.PlannedModel, node.PlannedEffort = p.Agent, p.Model, p.Effort
		}
		position[node.ID] = node.Position
		plan.Nodes = append(plan.Nodes, node)
	}
	for i := range plan.Nodes {
		list := byNode[string(plan.Nodes[i].ID)]
		// Deps are ordered by dependency position, not by id.
		for a := 1; a < len(list); a++ {
			for b := a; b > 0 && position[list[b]] < position[list[b-1]]; b-- {
				list[b], list[b-1] = list[b-1], list[b]
			}
		}
		plan.Nodes[i].DependsOn = list
	}
	return plan, nil
}

// UpsertWorkflowPlan stores a plan idempotently by (project, issue number). The
// node set is replaced: existing nodes keep their id, worker binding, segments
// and fingerprint; nodes absent from the input are deleted unless they already
// have a worker or recorded time, which fails with ErrWorkflowNodeInUse.
func (s *Store) UpsertWorkflowPlan(ctx context.Context, in domain.WorkflowPlanInput, now time.Time) (domain.WorkflowPlan, error) {
	if err := domain.ValidateWorkflowPlanInput(in); err != nil {
		return domain.WorkflowPlan{}, err
	}
	if in.Status == "" {
		in.Status = domain.WorkflowPlanPlanning
	}
	now = now.UTC()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return domain.WorkflowPlan{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.txQueries(tx)

	row, err := q.GetWorkflowPlanByIssue(ctx, gen.GetWorkflowPlanByIssueParams{ProjectID: string(in.ProjectID), IssueNumber: int64(in.IssueNumber)})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		row = gen.WorkflowPlan{ID: uuid.NewString(), ProjectID: string(in.ProjectID), IssueNumber: int64(in.IssueNumber), CreatedAt: now, UpdatedAt: now}
		if err := q.InsertWorkflowPlan(ctx, gen.InsertWorkflowPlanParams{
			ID: row.ID, ProjectID: row.ProjectID, OrchestratorSessionID: nullString(string(in.OrchestratorSessionID)),
			IssueNumber: row.IssueNumber, IssueURL: in.IssueURL, IssueTitle: in.IssueTitle, IssueBranch: in.IssueBranch,
			DefaultBranch: in.DefaultBranch, FinalPRURL: in.FinalPRURL, Status: string(in.Status),
			EstimateSeconds: nullInt(in.EstimateSeconds), CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			if isSQLiteForeignKey(err) {
				return domain.WorkflowPlan{}, fmt.Errorf("%w: unknown project or orchestrator session", domain.ErrWorkflowPlanInvalid)
			}
			return domain.WorkflowPlan{}, fmt.Errorf("insert workflow plan: %w", err)
		}
	case err != nil:
		return domain.WorkflowPlan{}, fmt.Errorf("get workflow plan: %w", err)
	default:
		current := workflowPlanFromRow(row)
		// Another orchestrator takes the issue over only once the owner ended
		// (or gave the plan up).
		if owner := current.OrchestratorSessionID; owner != "" && owner != in.OrchestratorSessionID && current.Status != domain.WorkflowPlanAbandoned {
			session, err := q.GetSession(ctx, owner)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return domain.WorkflowPlan{}, fmt.Errorf("get plan owner: %w", err)
			}
			if err == nil && !session.IsTerminated {
				return domain.WorkflowPlan{}, &domain.WorkflowIssueOwnedError{IssueNumber: in.IssueNumber, Owner: owner}
			}
		}
		same := current.OrchestratorSessionID == in.OrchestratorSessionID && current.IssueURL == in.IssueURL &&
			current.IssueTitle == in.IssueTitle && current.IssueBranch == in.IssueBranch &&
			current.DefaultBranch == in.DefaultBranch && current.FinalPRURL == in.FinalPRURL &&
			current.Status == in.Status && equalInt64Ptr(current.EstimateSeconds, in.EstimateSeconds)
		if !same {
			if err := q.UpdateWorkflowPlanDefinition(ctx, gen.UpdateWorkflowPlanDefinitionParams{
				OrchestratorSessionID: nullString(string(in.OrchestratorSessionID)), IssueURL: in.IssueURL, IssueTitle: in.IssueTitle,
				IssueBranch: in.IssueBranch, DefaultBranch: in.DefaultBranch, FinalPRURL: in.FinalPRURL, Status: string(in.Status),
				EstimateSeconds: nullInt(in.EstimateSeconds), UpdatedAt: now, ID: row.ID,
			}); err != nil {
				if isSQLiteForeignKey(err) {
					return domain.WorkflowPlan{}, fmt.Errorf("%w: unknown orchestrator session", domain.ErrWorkflowPlanInvalid)
				}
				return domain.WorkflowPlan{}, fmt.Errorf("update workflow plan: %w", err)
			}
		}
	}

	existing, err := q.ListWorkflowNodesByPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list workflow nodes: %w", err)
	}
	bySub := map[int]gen.WorkflowNode{}
	for _, n := range existing {
		bySub[int(n.SubIssueNumber)] = n
	}
	wanted := map[int]bool{}
	for _, n := range in.Nodes {
		wanted[n.SubIssueNumber] = true
	}
	added, err := q.ListDelegientAddedNodes(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list added workflow nodes: %w", err)
	}
	for _, n := range added {
		wanted[int(n)] = true
	}
	for _, n := range existing {
		if wanted[int(n.SubIssueNumber)] {
			continue
		}
		segments, err := q.CountWorkflowNodeSegments(ctx, n.ID)
		if err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("count node segments: %w", err)
		}
		if n.WorkerSessionID.Valid || segments > 0 {
			return domain.WorkflowPlan{}, fmt.Errorf("%w: sub-issue %d has a worker or recorded time", domain.ErrWorkflowNodeInUse, n.SubIssueNumber)
		}
		if err := q.DeleteWorkflowNode(ctx, n.ID); err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("delete workflow node: %w", err)
		}
	}
	ids := map[int]string{}
	for i, n := range in.Nodes {
		if cur, ok := bySub[n.SubIssueNumber]; ok {
			ids[n.SubIssueNumber] = cur.ID
			same := domain.WorkflowNodeKind(cur.Kind) == n.Kind && int(cur.Position) == i && cur.SubIssueURL == n.SubIssueURL &&
				cur.SubIssueTitle == n.SubIssueTitle && cur.Branch == n.Branch && equalInt64Ptr(intPtr(cur.EstimateSeconds), n.EstimateSeconds)
			if same {
				continue
			}
			if err := q.UpdateWorkflowNodeDefinition(ctx, gen.UpdateWorkflowNodeDefinitionParams{
				Kind: string(n.Kind), Position: int64(i), SubIssueURL: n.SubIssueURL, SubIssueTitle: n.SubIssueTitle,
				Branch: n.Branch, EstimateSeconds: nullInt(n.EstimateSeconds), UpdatedAt: now, ID: cur.ID,
			}); err != nil {
				return domain.WorkflowPlan{}, fmt.Errorf("update workflow node: %w", err)
			}
			continue
		}
		id := uuid.NewString()
		ids[n.SubIssueNumber] = id
		if err := q.InsertWorkflowNode(ctx, gen.InsertWorkflowNodeParams{
			ID: id, PlanID: row.ID, Kind: string(n.Kind), Position: int64(i), SubIssueNumber: int64(n.SubIssueNumber),
			SubIssueURL: n.SubIssueURL, SubIssueTitle: n.SubIssueTitle, Branch: n.Branch,
			EstimateSeconds: nullInt(n.EstimateSeconds), CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("insert workflow node: %w", err)
		}
	}

	for _, n := range in.Nodes {
		if n.Brief == nil {
			continue
		}
		if err := upsertNodeBrief(ctx, q, ids[n.SubIssueNumber], *n.Brief, now); err != nil {
			return domain.WorkflowPlan{}, err
		}
	}

	for _, n := range in.Nodes {
		if n.PlannedAgent == "" && n.PlannedModel == "" && n.PlannedEffort == "" {
			continue
		}
		if err := q.UpsertWorkflowNodePlannedAgent(ctx, gen.UpsertWorkflowNodePlannedAgentParams{
			NodeID: ids[n.SubIssueNumber], Agent: n.PlannedAgent, Model: n.PlannedModel, Effort: n.PlannedEffort,
		}); err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("upsert workflow node planned agent: %w", err)
		}
	}

	deps, err := q.ListWorkflowDepsByPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("list workflow deps: %w", err)
	}
	have := map[[2]string]bool{}
	for _, d := range deps {
		have[[2]string{d.NodeID, d.DependsOnNodeID}] = true
	}
	want := map[[2]string]bool{}
	for _, n := range in.Nodes {
		for _, dep := range n.DependsOn {
			want[[2]string{ids[n.SubIssueNumber], ids[dep]}] = true
		}
	}
	for key := range have {
		if want[key] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM workflow_node_deps WHERE node_id = ? AND depends_on_node_id = ?`, key[0], key[1]); err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("delete workflow dep: %w", err)
		}
	}
	for key := range want {
		if have[key] {
			continue
		}
		if err := q.InsertWorkflowDep(ctx, gen.InsertWorkflowDepParams{NodeID: key[0], DependsOnNodeID: key[1]}); err != nil {
			return domain.WorkflowPlan{}, fmt.Errorf("insert workflow dep: %w", err)
		}
	}

	fresh, err := q.GetWorkflowPlan(ctx, row.ID)
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("reload workflow plan: %w", err)
	}
	plan, err := loadWorkflowPlan(ctx, q, fresh)
	if err != nil {
		return domain.WorkflowPlan{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.WorkflowPlan{}, err
	}
	return plan, nil
}

// GetWorkflowPlan returns one plan with its nodes, or ErrWorkflowPlanNotFound.
func (s *Store) GetWorkflowPlan(ctx context.Context, id domain.WorkflowPlanID) (domain.WorkflowPlan, error) {
	row, err := s.qr.GetWorkflowPlan(ctx, string(id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkflowPlan{}, domain.ErrWorkflowPlanNotFound
	}
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("get workflow plan %s: %w", id, err)
	}
	return loadWorkflowPlan(ctx, s.qr, row)
}

// GetWorkflowPlanByOrchestrator returns the newest non-abandoned plan an
// orchestrator session owns, or ErrWorkflowPlanNotFound.
func (s *Store) GetWorkflowPlanByOrchestrator(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowPlan, error) {
	row, err := s.qr.GetWorkflowPlanByOrchestrator(ctx, nullString(string(sessionID)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkflowPlan{}, domain.ErrWorkflowPlanNotFound
	}
	if err != nil {
		return domain.WorkflowPlan{}, fmt.Errorf("get workflow plan for orchestrator %s: %w", sessionID, err)
	}
	return loadWorkflowPlan(ctx, s.qr, row)
}

// ListWorkflowPlans returns a project's plans, newest first.
func (s *Store) ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error) {
	rows, err := s.qr.ListWorkflowPlansByProject(ctx, string(projectID))
	if err != nil {
		return nil, fmt.Errorf("list workflow plans for project %s: %w", projectID, err)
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

// BindNodeWorker links a worker session to a node that has none yet. It reports
// whether the binding was written; an already-bound node is left untouched.
func (s *Store) BindNodeWorker(ctx context.Context, nodeID domain.WorkflowNodeID, sessionID domain.SessionID, now time.Time) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.BindWorkflowNodeWorker(ctx, gen.BindWorkflowNodeWorkerParams{
		WorkerSessionID: nullString(string(sessionID)), UpdatedAt: now.UTC(), ID: string(nodeID),
	})
	if err != nil {
		if isSQLiteForeignKey(err) {
			return false, fmt.Errorf("bind worker %s: unknown session: %w", sessionID, err)
		}
		return false, fmt.Errorf("bind worker %s to node %s: %w", sessionID, nodeID, err)
	}
	return n > 0, nil
}

// SetNodeBriefBodyIfEmpty stores a fetched sub-issue body as the node's brief
// body, only while the node has no body. It keeps any criteria and planned
// files already stored and reports whether the body was written.
func (s *Store) SetNodeBriefBodyIfEmpty(ctx context.Context, nodeID domain.WorkflowNodeID, body string, now time.Time) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.SetWorkflowNodeBriefBodyIfEmpty(ctx, gen.SetWorkflowNodeBriefBodyIfEmptyParams{NodeID: string(nodeID), Body: body, UpdatedAt: now.UTC()})
	if err != nil {
		return false, fmt.Errorf("set brief body of node %s: %w", nodeID, err)
	}
	return n > 0, nil
}

// ListActiveNodesForProject returns the nodes of every plan of a project that
// is not integrated or abandoned.
func (s *Store) ListActiveNodesForProject(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowNode, error) {
	rows, err := s.qr.ListWorkflowNodesByProject(ctx, string(projectID))
	if err != nil {
		return nil, fmt.Errorf("list active workflow nodes for project %s: %w", projectID, err)
	}
	out := make([]domain.WorkflowNode, 0, len(rows))
	for _, r := range rows {
		out = append(out, workflowNodeFromRow(r))
	}
	return out, nil
}

// FindNodeByWorker returns the node a worker session is bound to.
func (s *Store) FindNodeByWorker(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowNode, bool, error) {
	row, err := s.qr.FindWorkflowNodeByWorker(ctx, nullString(string(sessionID)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkflowNode{}, false, nil
	}
	if err != nil {
		return domain.WorkflowNode{}, false, fmt.Errorf("find workflow node for worker %s: %w", sessionID, err)
	}
	return workflowNodeFromRow(row), true, nil
}

// TransitionNodeSegment records one observation of a node subject (worker or
// reviewer) in one transaction. When fingerprint equals the stored one nothing
// is written and false is returned. Otherwise the fingerprint is stored (which
// fires one change event) and, when state differs from the open segment's, that
// segment is closed at max(at, startedAt) and a new one opened at the close
// time.
func (s *Store) TransitionNodeSegment(ctx context.Context, nodeID domain.WorkflowNodeID, subjectKind, subjectID, state string, at time.Time, fingerprint string) (bool, error) {
	at = at.UTC()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.txQueries(tx)

	node, err := q.GetWorkflowNode(ctx, string(nodeID))
	if err != nil {
		return false, fmt.Errorf("get workflow node %s: %w", nodeID, err)
	}
	if node.Fingerprint == fingerprint {
		return false, nil
	}
	open, err := q.GetOpenWorkflowSegment(ctx, gen.GetOpenWorkflowSegmentParams{NodeID: string(nodeID), SubjectKind: subjectKind})
	hasOpen := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("get open segment: %w", err)
	}
	if !hasOpen || open.State != state || open.SubjectID != subjectID {
		start := at
		if hasOpen {
			if start.Before(open.StartedAt) {
				start = open.StartedAt.UTC()
			}
			if err := q.CloseWorkflowSegment(ctx, gen.CloseWorkflowSegmentParams{EndedAt: sql.NullTime{Time: start, Valid: true}, ID: open.ID}); err != nil {
				return false, fmt.Errorf("close segment: %w", err)
			}
		}
		if err := q.InsertWorkflowSegment(ctx, gen.InsertWorkflowSegmentParams{
			PlanID: node.PlanID, NodeID: node.ID, SubjectKind: subjectKind, SubjectID: subjectID, State: state, StartedAt: start,
		}); err != nil {
			return false, fmt.Errorf("open segment: %w", err)
		}
	}
	if err := q.SetWorkflowNodeFingerprint(ctx, gen.SetWorkflowNodeFingerprintParams{Fingerprint: fingerprint, UpdatedAt: at, ID: node.ID}); err != nil {
		return false, fmt.Errorf("set fingerprint: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// CloseOpenSegments ends every open segment of a node at max(at, startedAt).
func (s *Store) CloseOpenSegments(ctx context.Context, nodeID domain.WorkflowNodeID, at time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.CloseOpenWorkflowSegmentsOfNode(ctx, gen.CloseOpenWorkflowSegmentsOfNodeParams{EndedAt: at.UTC(), NodeID: string(nodeID)}); err != nil {
		return fmt.Errorf("close open segments of node %s: %w", nodeID, err)
	}
	return nil
}

// ListWorkflowSegments returns a plan's segments ordered by start time then id.
func (s *Store) ListWorkflowSegments(ctx context.Context, planID domain.WorkflowPlanID) ([]domain.WorkflowSegment, error) {
	rows, err := s.qr.ListWorkflowSegmentsByPlan(ctx, string(planID))
	if err != nil {
		return nil, fmt.Errorf("list workflow segments for plan %s: %w", planID, err)
	}
	out := make([]domain.WorkflowSegment, 0, len(rows))
	for _, r := range rows {
		out = append(out, workflowSegmentFromRow(r))
	}
	return out, nil
}

// SetWorkflowPlanTimes records when a plan started and finished and its status.
func (s *Store) SetWorkflowPlanTimes(ctx context.Context, planID domain.WorkflowPlanID, startedAt, finishedAt *time.Time, status domain.WorkflowPlanStatus, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.SetWorkflowPlanTimes(ctx, gen.SetWorkflowPlanTimesParams{
		StartedAt: wfNullTime(startedAt), FinishedAt: wfNullTime(finishedAt), Status: string(status), UpdatedAt: now.UTC(), ID: string(planID),
	}); err != nil {
		return fmt.Errorf("set workflow plan %s times: %w", planID, err)
	}
	return nil
}

func upsertNodeBrief(ctx context.Context, q *gen.Queries, nodeID string, b domain.WorkflowNodeBrief, now time.Time) error {
	criteria := b.Criteria
	if criteria == nil {
		criteria = []domain.WorkflowCriterion{}
	}
	files := b.PlannedFiles
	if files == nil {
		files = []string{}
	}
	criteriaJSON, err := json.Marshal(criteria)
	if err != nil {
		return fmt.Errorf("encode brief criteria: %w", err)
	}
	filesJSON, err := json.Marshal(files)
	if err != nil {
		return fmt.Errorf("encode brief files: %w", err)
	}
	if err := q.UpsertWorkflowNodeBrief(ctx, gen.UpsertWorkflowNodeBriefParams{
		NodeID: nodeID, Body: b.Body, CriteriaJson: string(criteriaJSON), PlannedFilesJson: string(filesJSON), UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("upsert workflow node brief: %w", err)
	}
	return nil
}

func loadNodeBriefs(ctx context.Context, q *gen.Queries, planID string) (map[domain.WorkflowNodeID]*domain.WorkflowNodeBrief, error) {
	rows, err := q.ListWorkflowNodeBriefsByPlan(ctx, planID)
	if err != nil {
		return nil, fmt.Errorf("list workflow node briefs for plan %s: %w", planID, err)
	}
	out := make(map[domain.WorkflowNodeID]*domain.WorkflowNodeBrief, len(rows))
	for _, r := range rows {
		b := &domain.WorkflowNodeBrief{Body: r.Body, Criteria: []domain.WorkflowCriterion{}, PlannedFiles: []string{}}
		if err := json.Unmarshal([]byte(r.CriteriaJson), &b.Criteria); err != nil {
			return nil, fmt.Errorf("decode brief criteria of node %s: %w", r.NodeID, err)
		}
		if err := json.Unmarshal([]byte(r.PlannedFilesJson), &b.PlannedFiles); err != nil {
			return nil, fmt.Errorf("decode brief files of node %s: %w", r.NodeID, err)
		}
		out[domain.WorkflowNodeID(r.NodeID)] = b
	}
	return out, nil
}
