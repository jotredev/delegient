-- +goose Up
-- Which orchestrator a worker session belongs to, so several live orchestrators
-- of one project can each list their own workers. NULL for orchestrators and
-- for tasks a person started.
ALTER TABLE sessions ADD COLUMN orchestrator_session_id TEXT
    REFERENCES sessions (id) ON DELETE SET NULL;

CREATE INDEX idx_sessions_orchestrator ON sessions (orchestrator_session_id)
    WHERE orchestrator_session_id IS NOT NULL;

-- Backfill what workflow plans already record: the worker bound to a plan node
-- belongs to that plan's orchestrator. A worker bound to several nodes takes
-- the most recently updated one.
UPDATE sessions
SET orchestrator_session_id = (
    SELECT o.id
    FROM workflow_nodes n
    JOIN workflow_plans p ON p.id = n.plan_id
    JOIN sessions o ON o.id = p.orchestrator_session_id
    WHERE n.worker_session_id = sessions.id
        AND o.kind = 'orchestrator'
        AND o.project_id = sessions.project_id
    ORDER BY n.updated_at DESC, n.id DESC
    LIMIT 1
)
WHERE kind = 'worker'
    AND id IN (SELECT worker_session_id FROM workflow_nodes WHERE worker_session_id IS NOT NULL);

-- +goose Down
DROP INDEX idx_sessions_orchestrator;
ALTER TABLE sessions DROP COLUMN orchestrator_session_id;
