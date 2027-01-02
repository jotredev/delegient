-- Launching an idea into a single worker (issue #214).
--
-- A launch is recorded before its session is asked for, so
-- orchestrator_session_id is empty until the session is seen: it then holds the
-- orchestrator, or the worker when target is 'worker'. The session is found by
-- its client request id, 'planning:<project>:<request_id>', which a queued
-- worker spawn carries too.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE planning_idea_launches ADD COLUMN target TEXT NOT NULL DEFAULT 'orchestrator'
    CHECK (target IN ('orchestrator', 'worker'));
-- +goose StatementEnd

-- A launch's worker entering or leaving the queue changes its idea.
-- +goose StatementBegin
CREATE TRIGGER planning_queue_cdc_insert
AFTER INSERT ON worker_spawn_queue
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT i.project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', i.project_id, 'ideaId', i.id), datetime('now')
    FROM planning_idea_launches l JOIN planning_ideas i ON i.id = l.idea_id
    WHERE i.project_id = NEW.project_id
        AND json_extract(NEW.request_json, '$.clientRequestId') = 'planning:' || i.project_id || ':' || l.request_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_queue_cdc_delete
AFTER DELETE ON worker_spawn_queue
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT i.project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', i.project_id, 'ideaId', i.id), datetime('now')
    FROM planning_idea_launches l JOIN planning_ideas i ON i.id = l.idea_id
    WHERE i.project_id = OLD.project_id
        AND json_extract(OLD.request_json, '$.clientRequestId') = 'planning:' || i.project_id || ':' || l.request_id;
END;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER planning_queue_cdc_insert;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TRIGGER planning_queue_cdc_delete;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE planning_idea_launches DROP COLUMN target;
-- +goose StatementEnd
