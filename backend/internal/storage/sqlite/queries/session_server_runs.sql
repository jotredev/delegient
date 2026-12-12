-- name: InsertSessionServerRun :one
INSERT INTO session_server_runs (session_id, port, url, command, started_at)
VALUES (?, ?, ?, ?, ?)
RETURNING id;

-- name: StopSessionServerRun :exec
UPDATE session_server_runs SET stopped_at = ?, exit_reason = ? WHERE id = ? AND stopped_at IS NULL;

-- name: ListSessionServerRuns :many
SELECT id, session_id, port, url, command, started_at, stopped_at, exit_reason
FROM session_server_runs WHERE session_id = ? ORDER BY started_at DESC, id DESC LIMIT ?;

-- name: CloseOpenSessionServerRuns :execrows
UPDATE session_server_runs SET stopped_at = ?, exit_reason = ? WHERE stopped_at IS NULL;
