-- name: InsertQueuedSpawn :one
INSERT INTO worker_spawn_queue (project_id, issue_number, request_json, reason, waiting_on_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListQueuedSpawns :many
SELECT id, project_id, issue_number, request_json, reason, waiting_on_json, created_at
FROM worker_spawn_queue WHERE project_id = ? ORDER BY created_at, id;

-- name: ListQueuedProjects :many
SELECT DISTINCT project_id FROM worker_spawn_queue ORDER BY project_id;

-- name: FindQueuedSpawnByIssue :one
SELECT id, project_id, issue_number, request_json, reason, waiting_on_json, created_at
FROM worker_spawn_queue WHERE project_id = ? AND issue_number = ? AND issue_number > 0;

-- name: SetQueuedSpawnReason :execrows
UPDATE worker_spawn_queue SET reason = ?, waiting_on_json = ? WHERE id = ?;

-- name: DeleteQueuedSpawn :execrows
DELETE FROM worker_spawn_queue WHERE id = ?;

-- name: ReassignQueuedSpawnParent :exec
UPDATE worker_spawn_queue
SET request_json = json_set(request_json, '$.parentSessionId', CAST(sqlc.arg(to_id) AS TEXT))
WHERE json_extract(request_json, '$.parentSessionId') = CAST(sqlc.arg(from_id) AS TEXT);

-- name: OrchestratorHoldsWork :one
SELECT CAST(
    EXISTS (SELECT 1 FROM conversations c
        WHERE c.current_session_id = CAST(sqlc.arg(id) AS TEXT) AND c.scope = 'project' AND c.latest_sequence > 0)
    OR EXISTS (SELECT 1 FROM sessions s WHERE s.orchestrator_session_id = CAST(sqlc.arg(id) AS TEXT))
    OR EXISTS (SELECT 1 FROM workflow_plans p
        WHERE p.orchestrator_session_id = CAST(sqlc.arg(id) AS TEXT) AND p.status <> 'abandoned')
    OR EXISTS (SELECT 1 FROM worker_spawn_queue q
        WHERE json_extract(q.request_json, '$.parentSessionId') = CAST(sqlc.arg(id) AS TEXT))
    OR EXISTS (SELECT 1 FROM planning_idea_launches l
        WHERE l.orchestrator_session_id = CAST(sqlc.arg(id) AS TEXT) AND l.integrated_at IS NULL)
AS INTEGER) AS holds;
