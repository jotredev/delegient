-- Worker spawns waiting in a project's queue (issue #14).
--
-- An orchestrator's spawn past the project's worker limit, or before the
-- sub-issues it depends on are merged into the issue branch, waits here until
-- the daemon starts it. request_json keeps the spawn request to replay;
-- waiting_on_json lists the sub-issue numbers still awaited. An issue is
-- queued at most once per project; entries without an issue use 0.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE worker_spawn_queue (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id      TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    issue_number    INTEGER NOT NULL DEFAULT 0 CHECK (issue_number >= 0),
    request_json    TEXT NOT NULL,
    reason          TEXT NOT NULL CHECK (reason IN ('capacity', 'dependencies')),
    waiting_on_json TEXT NOT NULL DEFAULT '[]',
    created_at      TIMESTAMP NOT NULL
);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE INDEX worker_spawn_queue_project_issue
    ON worker_spawn_queue (project_id, issue_number) WHERE issue_number > 0;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX worker_spawn_queue_project_created
    ON worker_spawn_queue (project_id, created_at, id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE worker_spawn_queue;
-- +goose StatementEnd
