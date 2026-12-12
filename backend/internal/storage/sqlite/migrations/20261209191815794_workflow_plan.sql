-- Orchestrator workflow plans (issue #32, part of #19).
--
-- workflow_plans / workflow_nodes / workflow_node_deps own the relation
-- sub-issue <-> worker session <-> dependencies so a plan survives restarts.
-- The reviewer relation is NOT stored: it is a join on
-- review.session_id = workflow_nodes.worker_session_id.
--
-- No display status is stored. workflow_nodes.fingerprint is an opaque change
-- detector written by the daemon tracker. workflow_time_segments is an
-- append-only observation log of derived state transitions (history cannot be
-- re-derived), never read as current status.
--
-- Change events: AFTER triggers write change_log rows with the existing
-- 'session_updated' event type and payload kind 'workflow_plan', so no
-- change_log CHECK rebuild is needed (same precedent as kind 'model_catalog').

-- +goose Up
-- +goose StatementBegin
CREATE TABLE workflow_plans (
    id                      TEXT PRIMARY KEY,
    project_id              TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    orchestrator_session_id TEXT REFERENCES sessions (id) ON DELETE SET NULL,
    issue_number            INTEGER NOT NULL,
    issue_url               TEXT NOT NULL DEFAULT '',
    issue_title             TEXT NOT NULL DEFAULT '',
    issue_branch            TEXT NOT NULL DEFAULT '',
    default_branch          TEXT NOT NULL DEFAULT '',
    final_pr_url            TEXT NOT NULL DEFAULT '',
    status                  TEXT NOT NULL DEFAULT 'planning'
        CHECK (status IN ('planning', 'running', 'syncing', 'ready', 'integrated', 'abandoned')),
    estimate_seconds        INTEGER CHECK (estimate_seconds IS NULL OR estimate_seconds >= 0),
    started_at              TIMESTAMP,
    finished_at             TIMESTAMP,
    created_at              TIMESTAMP NOT NULL,
    updated_at              TIMESTAMP NOT NULL,
    UNIQUE (project_id, issue_number)
);
CREATE INDEX idx_workflow_plans_orchestrator ON workflow_plans (orchestrator_session_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE workflow_nodes (
    id                 TEXT PRIMARY KEY,
    plan_id            TEXT NOT NULL REFERENCES workflow_plans (id) ON DELETE CASCADE,
    kind               TEXT NOT NULL DEFAULT 'worker' CHECK (kind IN ('worker', 'sync', 'e2e')),
    position           INTEGER NOT NULL DEFAULT 0,
    sub_issue_number   INTEGER NOT NULL,
    sub_issue_url      TEXT NOT NULL DEFAULT '',
    sub_issue_title    TEXT NOT NULL DEFAULT '',
    branch             TEXT NOT NULL DEFAULT '',
    worker_session_id  TEXT REFERENCES sessions (id) ON DELETE SET NULL,
    estimate_seconds   INTEGER CHECK (estimate_seconds IS NULL OR estimate_seconds >= 0),
    fingerprint        TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMP NOT NULL,
    updated_at         TIMESTAMP NOT NULL,
    UNIQUE (plan_id, sub_issue_number)
);
CREATE INDEX idx_workflow_nodes_worker ON workflow_nodes (worker_session_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE workflow_node_deps (
    node_id            TEXT NOT NULL REFERENCES workflow_nodes (id) ON DELETE CASCADE,
    depends_on_node_id TEXT NOT NULL REFERENCES workflow_nodes (id) ON DELETE CASCADE,
    PRIMARY KEY (node_id, depends_on_node_id),
    CHECK (node_id <> depends_on_node_id)
);
CREATE INDEX idx_workflow_node_deps_dep ON workflow_node_deps (depends_on_node_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE workflow_time_segments (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    plan_id      TEXT NOT NULL REFERENCES workflow_plans (id) ON DELETE CASCADE,
    node_id      TEXT NOT NULL REFERENCES workflow_nodes (id) ON DELETE CASCADE,
    subject_kind TEXT NOT NULL CHECK (subject_kind IN ('worker', 'reviewer')),
    subject_id   TEXT NOT NULL DEFAULT '',
    state        TEXT NOT NULL,
    started_at   TIMESTAMP NOT NULL,
    ended_at     TIMESTAMP
);
CREATE INDEX idx_workflow_time_segments_plan ON workflow_time_segments (plan_id, started_at, id);
CREATE UNIQUE INDEX idx_workflow_time_segments_open
    ON workflow_time_segments (node_id, subject_kind) WHERE ended_at IS NULL;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_plans_cdc_insert
AFTER INSERT ON workflow_plans
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (NEW.project_id, NEW.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', NEW.id, 'projectId', NEW.project_id, 'issueNumber', NEW.issue_number),
        datetime('now'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_plans_cdc_update
AFTER UPDATE ON workflow_plans
WHEN OLD.orchestrator_session_id IS NOT NEW.orchestrator_session_id
    OR OLD.issue_url IS NOT NEW.issue_url
    OR OLD.issue_title IS NOT NEW.issue_title
    OR OLD.issue_branch IS NOT NEW.issue_branch
    OR OLD.default_branch IS NOT NEW.default_branch
    OR OLD.final_pr_url IS NOT NEW.final_pr_url
    OR OLD.status IS NOT NEW.status
    OR OLD.estimate_seconds IS NOT NEW.estimate_seconds
    OR (OLD.started_at IS NULL) <> (NEW.started_at IS NULL)
    OR (OLD.finished_at IS NULL) <> (NEW.finished_at IS NULL)
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    VALUES (NEW.project_id, NEW.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', NEW.id, 'projectId', NEW.project_id, 'issueNumber', NEW.issue_number),
        datetime('now'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_nodes_cdc_insert
AFTER INSERT ON workflow_nodes
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_plans p WHERE p.id = NEW.plan_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_nodes_cdc_update
AFTER UPDATE ON workflow_nodes
WHEN OLD.kind IS NOT NEW.kind
    OR OLD.position IS NOT NEW.position
    OR OLD.sub_issue_url IS NOT NEW.sub_issue_url
    OR OLD.sub_issue_title IS NOT NEW.sub_issue_title
    OR OLD.branch IS NOT NEW.branch
    OR OLD.worker_session_id IS NOT NEW.worker_session_id
    OR OLD.estimate_seconds IS NOT NEW.estimate_seconds
    OR OLD.fingerprint IS NOT NEW.fingerprint
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_plans p WHERE p.id = NEW.plan_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_nodes_cdc_delete
AFTER DELETE ON workflow_nodes
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_plans p WHERE p.id = OLD.plan_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_deps_cdc_insert
AFTER INSERT ON workflow_node_deps
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id WHERE n.id = NEW.node_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_deps_cdc_delete
AFTER DELETE ON workflow_node_deps
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id WHERE n.id = OLD.node_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_time_segments_cdc_insert
AFTER INSERT ON workflow_time_segments
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_plans p WHERE p.id = NEW.plan_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_time_segments_cdc_close
AFTER UPDATE OF ended_at ON workflow_time_segments
WHEN (OLD.ended_at IS NULL) <> (NEW.ended_at IS NULL)
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_plans p WHERE p.id = NEW.plan_id;
END;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS workflow_time_segments_cdc_close;
DROP TRIGGER IF EXISTS workflow_time_segments_cdc_insert;
DROP TRIGGER IF EXISTS workflow_node_deps_cdc_delete;
DROP TRIGGER IF EXISTS workflow_node_deps_cdc_insert;
DROP TRIGGER IF EXISTS workflow_nodes_cdc_delete;
DROP TRIGGER IF EXISTS workflow_nodes_cdc_update;
DROP TRIGGER IF EXISTS workflow_nodes_cdc_insert;
DROP TRIGGER IF EXISTS workflow_plans_cdc_update;
DROP TRIGGER IF EXISTS workflow_plans_cdc_insert;
DROP TABLE workflow_time_segments;
DROP TABLE workflow_node_deps;
DROP TABLE workflow_nodes;
DROP TABLE workflow_plans;
-- +goose StatementEnd
