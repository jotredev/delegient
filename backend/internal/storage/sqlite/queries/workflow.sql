-- name: GetWorkflowPlanByIssue :one
SELECT id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, started_at, finished_at, created_at, updated_at
FROM workflow_plans WHERE project_id = ? AND issue_number = ?;

-- name: GetWorkflowPlan :one
SELECT id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, started_at, finished_at, created_at, updated_at
FROM workflow_plans WHERE id = ?;

-- name: GetWorkflowPlanByOrchestrator :one
SELECT id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, started_at, finished_at, created_at, updated_at
FROM workflow_plans
WHERE orchestrator_session_id = ? AND status <> 'abandoned'
ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: ListWorkflowPlansByProject :many
SELECT id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, started_at, finished_at, created_at, updated_at
FROM workflow_plans WHERE project_id = ? ORDER BY created_at DESC, id DESC;

-- name: InsertWorkflowPlan :exec
INSERT INTO workflow_plans (id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateWorkflowPlanDefinition :exec
UPDATE workflow_plans SET
    orchestrator_session_id = ?,
    issue_url = ?,
    issue_title = ?,
    issue_branch = ?,
    default_branch = ?,
    final_pr_url = ?,
    status = ?,
    estimate_seconds = ?,
    updated_at = ?
WHERE id = ?;

-- name: SetWorkflowPlanTimes :exec
UPDATE workflow_plans SET started_at = ?, finished_at = ?, status = ?, updated_at = ? WHERE id = ?;

-- name: ListWorkflowNodesByPlan :many
SELECT id, plan_id, kind, position, sub_issue_number, sub_issue_url, sub_issue_title, branch, worker_session_id, estimate_seconds, fingerprint, created_at, updated_at, added_by_delegient
FROM workflow_nodes WHERE plan_id = ? ORDER BY position, sub_issue_number;

-- name: ListWorkflowNodesByProject :many
SELECT n.id, n.plan_id, n.kind, n.position, n.sub_issue_number, n.sub_issue_url, n.sub_issue_title, n.branch, n.worker_session_id, n.estimate_seconds, n.fingerprint, n.created_at, n.updated_at, n.added_by_delegient
FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id
WHERE p.project_id = ? AND p.status NOT IN ('integrated', 'abandoned')
ORDER BY p.created_at, n.position, n.sub_issue_number;

-- name: GetWorkflowNode :one
SELECT id, plan_id, kind, position, sub_issue_number, sub_issue_url, sub_issue_title, branch, worker_session_id, estimate_seconds, fingerprint, created_at, updated_at, added_by_delegient
FROM workflow_nodes WHERE id = ?;

-- name: FindWorkflowNodeByWorker :one
SELECT id, plan_id, kind, position, sub_issue_number, sub_issue_url, sub_issue_title, branch, worker_session_id, estimate_seconds, fingerprint, created_at, updated_at, added_by_delegient
FROM workflow_nodes WHERE worker_session_id = ? ORDER BY updated_at DESC, id DESC LIMIT 1;

-- name: InsertWorkflowNode :exec
INSERT INTO workflow_nodes (id, plan_id, kind, position, sub_issue_number, sub_issue_url, sub_issue_title, branch, estimate_seconds, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateWorkflowNodeDefinition :exec
UPDATE workflow_nodes SET kind = ?, position = ?, sub_issue_url = ?, sub_issue_title = ?, branch = ?, estimate_seconds = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteWorkflowNode :exec
DELETE FROM workflow_nodes WHERE id = ?;

-- name: CountWorkflowNodeSegments :one
SELECT COUNT(*) FROM workflow_time_segments WHERE node_id = ?;

-- name: BindWorkflowNodeWorker :execrows
UPDATE workflow_nodes SET worker_session_id = ?, updated_at = ? WHERE id = ? AND (worker_session_id IS NULL OR worker_session_id = '');

-- name: ListWorkflowDepsByPlan :many
SELECT d.node_id, d.depends_on_node_id
FROM workflow_node_deps d JOIN workflow_nodes n ON n.id = d.node_id
WHERE n.plan_id = ?
ORDER BY n.position, n.sub_issue_number, d.depends_on_node_id;

-- name: InsertWorkflowDep :exec
INSERT OR IGNORE INTO workflow_node_deps (node_id, depends_on_node_id) VALUES (?, ?);

-- name: DeleteWorkflowDepsOfNode :exec
DELETE FROM workflow_node_deps WHERE node_id = ?;

-- name: GetOpenWorkflowSegment :one
SELECT id, plan_id, node_id, subject_kind, subject_id, state, started_at, ended_at
FROM workflow_time_segments WHERE node_id = ? AND subject_kind = ? AND ended_at IS NULL;

-- name: InsertWorkflowSegment :exec
INSERT INTO workflow_time_segments (plan_id, node_id, subject_kind, subject_id, state, started_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: CloseWorkflowSegment :exec
UPDATE workflow_time_segments SET ended_at = ? WHERE id = ? AND ended_at IS NULL;

-- name: CloseOpenWorkflowSegmentsOfNode :exec
UPDATE workflow_time_segments SET ended_at = CASE WHEN started_at > sqlc.arg(ended_at) THEN started_at ELSE sqlc.arg(ended_at) END WHERE node_id = sqlc.arg(node_id) AND ended_at IS NULL;

-- name: ListWorkflowSegmentsByPlan :many
SELECT id, plan_id, node_id, subject_kind, subject_id, state, started_at, ended_at
FROM workflow_time_segments WHERE plan_id = ? ORDER BY started_at, id;

-- name: GetWorkflowNodeFingerprint :one
SELECT fingerprint FROM workflow_nodes WHERE id = ?;

-- name: SetWorkflowNodeFingerprint :exec
UPDATE workflow_nodes SET fingerprint = ?, updated_at = ? WHERE id = ?;

-- name: ListActiveWorkflowPlans :many
SELECT id, project_id, orchestrator_session_id, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds, started_at, finished_at, created_at, updated_at
FROM workflow_plans WHERE status NOT IN ('integrated', 'abandoned') ORDER BY created_at, id;

-- name: UpsertWorkflowNodeBrief :exec
INSERT INTO workflow_node_briefs (node_id, body, criteria_json, planned_files_json, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (node_id) DO UPDATE SET
    body = excluded.body,
    criteria_json = excluded.criteria_json,
    planned_files_json = excluded.planned_files_json,
    updated_at = excluded.updated_at;

-- name: ListWorkflowNodeBriefsByPlan :many
SELECT b.node_id, b.body, b.criteria_json, b.planned_files_json, b.updated_at
FROM workflow_node_briefs b JOIN workflow_nodes n ON n.id = b.node_id
WHERE n.plan_id = ?;

-- name: UpsertWorkflowNodePlannedAgent :exec
INSERT INTO workflow_node_planned_agents (node_id, agent, model, effort)
VALUES (?, ?, ?, ?)
ON CONFLICT (node_id) DO UPDATE SET
    agent = excluded.agent,
    model = excluded.model,
    effort = excluded.effort;

-- name: ListWorkflowNodePlannedAgentsByPlan :many
SELECT a.node_id, a.agent, a.model, a.effort
FROM workflow_node_planned_agents a JOIN workflow_nodes n ON n.id = a.node_id
WHERE n.plan_id = ?;

-- name: SetWorkflowNodeBriefBodyIfEmpty :execrows
INSERT INTO workflow_node_briefs (node_id, body, criteria_json, planned_files_json, updated_at)
VALUES (?, ?, '[]', '[]', ?)
ON CONFLICT (node_id) DO UPDATE SET
    body = excluded.body,
    updated_at = excluded.updated_at
WHERE workflow_node_briefs.body = '';

-- name: ReassignWorkflowPlanOrchestrator :exec
UPDATE workflow_plans SET orchestrator_session_id = ?, updated_at = ?
WHERE orchestrator_session_id = ? AND status <> 'abandoned';
