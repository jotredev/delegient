-- Project planning (issue #154, part of #152).
--
-- 1. sessions.kind also accepts 'planner'. SQLite cannot ALTER a CHECK, so the
--    constraint text is rewritten in place, as the harness migrations do:
--    every row, index, trigger and foreign key of sessions stays as it is.
-- 2. The idea registry: ideas, their document versions, their questions and
--    the orchestrators they were launched into.
--
-- No display status is stored. The launch and issue columns are observed facts
-- and request markers; an idea's status is derived from them on read.
--
-- Change events reuse the 'session_updated' event type with payload kind
-- 'planning', so change_log needs no rebuild (same precedent as the workflow
-- plan triggers).

-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
PRAGMA writable_schema = ON;
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE sqlite_master
SET sql = replace(
    sql,
    'CHECK (kind IN (''worker'', ''orchestrator''))',
    'CHECK (kind IN (''worker'', ''orchestrator'', ''planner''))'
)
WHERE type = 'table' AND name = 'sessions';
-- +goose StatementEnd
-- +goose StatementBegin
PRAGMA writable_schema = RESET;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TEMP TABLE IF NOT EXISTS planner_kind_guard (valid INTEGER NOT NULL CHECK (valid = 1));
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO planner_kind_guard (valid)
SELECT CASE WHEN instr(sql, '''planner''') > 0 THEN 1 ELSE 0 END
FROM sqlite_master WHERE type = 'table' AND name = 'sessions';
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE planner_kind_guard;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_chats (
    session_id TEXT PRIMARY KEY REFERENCES sessions (id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    locale     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL
);
CREATE INDEX idx_planning_chats_project ON planning_chats (project_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_ideas (
    id                TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    chat_session_id   TEXT REFERENCES sessions (id) ON DELETE SET NULL,
    title             TEXT NOT NULL,
    summary           TEXT NOT NULL DEFAULT '',
    body              TEXT NOT NULL DEFAULT '',
    locale            TEXT NOT NULL DEFAULT '',
    version           INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    author            TEXT NOT NULL CHECK (author IN ('agent', 'user')),
    complete          BOOLEAN NOT NULL DEFAULT FALSE,
    done_at           TIMESTAMP,
    issue_provider    TEXT NOT NULL DEFAULT '',
    issue_repo        TEXT NOT NULL DEFAULT '',
    issue_number      INTEGER NOT NULL DEFAULT 0,
    issue_url         TEXT NOT NULL DEFAULT '',
    issue_closed_at   TIMESTAMP,
    issue_requested_at TIMESTAMP,
    created_at        TIMESTAMP NOT NULL,
    updated_at        TIMESTAMP NOT NULL
);
CREATE INDEX idx_planning_ideas_project ON planning_ideas (project_id, updated_at);
CREATE INDEX idx_planning_ideas_chat ON planning_ideas (chat_session_id)
    WHERE chat_session_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_idea_versions (
    idea_id    TEXT NOT NULL REFERENCES planning_ideas (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    title      TEXT NOT NULL,
    summary    TEXT NOT NULL,
    body       TEXT NOT NULL,
    author     TEXT NOT NULL CHECK (author IN ('agent', 'user')),
    created_at TIMESTAMP NOT NULL,
    PRIMARY KEY (idea_id, version)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_questions (
    id           TEXT PRIMARY KEY,
    idea_id      TEXT NOT NULL REFERENCES planning_ideas (id) ON DELETE CASCADE,
    text         TEXT NOT NULL,
    options      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(options)),
    answer       TEXT NOT NULL DEFAULT '',
    asked_at     TIMESTAMP NOT NULL,
    answered_at  TIMESTAMP,
    -- Set once the answer reached the chat. NULL with answered_at set and
    -- needs_delivery means it is still owed.
    needs_delivery BOOLEAN NOT NULL DEFAULT FALSE,
    delivered_at TIMESTAMP
);
CREATE INDEX idx_planning_questions_idea ON planning_questions (idea_id, asked_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_idea_launches (
    id                      TEXT PRIMARY KEY,
    idea_id                 TEXT NOT NULL REFERENCES planning_ideas (id) ON DELETE CASCADE,
    -- No foreign key: the history outlives a deleted orchestrator.
    orchestrator_session_id TEXT NOT NULL,
    request_id              TEXT NOT NULL DEFAULT '',
    -- When this launch's work was seen integrated.
    integrated_at           TIMESTAMP,
    created_at              TIMESTAMP NOT NULL
);
CREATE INDEX idx_planning_launches_idea ON planning_idea_launches (idea_id, created_at);
CREATE UNIQUE INDEX idx_planning_launches_request ON planning_idea_launches (idea_id, request_id)
    WHERE request_id <> '';
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_ideas_cdc_insert
AFTER INSERT ON planning_ideas
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (NEW.project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', NEW.project_id, 'ideaId', NEW.id),
        datetime('now'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_ideas_cdc_update
AFTER UPDATE ON planning_ideas
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (NEW.project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', NEW.project_id, 'ideaId', NEW.id),
        datetime('now'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_ideas_cdc_delete
AFTER DELETE ON planning_ideas
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (OLD.project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', OLD.project_id, 'ideaId', OLD.id),
        datetime('now'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_questions_cdc_insert
AFTER INSERT ON planning_questions
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', project_id, 'ideaId', id), datetime('now')
    FROM planning_ideas WHERE id = NEW.idea_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_questions_cdc_update
AFTER UPDATE ON planning_questions
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', project_id, 'ideaId', id), datetime('now')
    FROM planning_ideas WHERE id = NEW.idea_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_questions_cdc_delete
AFTER DELETE ON planning_questions
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', project_id, 'ideaId', id), datetime('now')
    FROM planning_ideas WHERE id = OLD.idea_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_launches_cdc_insert
AFTER INSERT ON planning_idea_launches
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', project_id, 'ideaId', id), datetime('now')
    FROM planning_ideas WHERE id = NEW.idea_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER planning_launches_cdc_update
AFTER UPDATE ON planning_idea_launches
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT project_id, NULL, 'session_updated',
        json_object('kind', 'planning', 'projectId', project_id, 'ideaId', id), datetime('now')
    FROM planning_ideas WHERE id = NEW.idea_id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE planning_idea_launches;
DROP TABLE planning_questions;
DROP TABLE planning_idea_versions;
DROP TABLE planning_ideas;
DROP TABLE planning_chats;
-- Narrowing the sessions.kind CHECK again would refuse existing planner rows,
-- so it stays open.
