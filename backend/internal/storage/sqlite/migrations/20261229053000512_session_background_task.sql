-- +goose Up
ALTER TABLE sessions ADD COLUMN background_task_since TIMESTAMP;
ALTER TABLE sessions ADD COLUMN background_task_ended_at TIMESTAMP;
ALTER TABLE sessions ADD COLUMN background_task_shells_only BOOLEAN NOT NULL DEFAULT FALSE;

-- Send the session invalidation only when the wait changes, without moving the
-- session's user-visible updated_at/board recency.
-- +goose StatementBegin
CREATE TRIGGER sessions_background_task_cdc_update
AFTER UPDATE OF background_task_since ON sessions
WHEN OLD.background_task_since IS NOT NEW.background_task_since
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (NEW.project_id, NEW.id, 'session_updated',
        json_object('id', NEW.id),
        CURRENT_TIMESTAMP);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER sessions_background_task_cdc_update;
ALTER TABLE sessions DROP COLUMN background_task_shells_only;
ALTER TABLE sessions DROP COLUMN background_task_ended_at;
ALTER TABLE sessions DROP COLUMN background_task_since;
