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
