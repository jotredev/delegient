-- Sub-issue brief of a workflow node (issue #44, gap G1; part of #19).
--
-- The orchestrator reports each sub-issue's body, acceptance criteria (with
-- the result it recorded per criterion) and planned files with its plan. They
-- are facts the orchestrator supplied, kept beside the node so the workflow
-- detail panels can show them. A node without a row has no brief.
--
-- A brief change emits the same 'workflow_plan' change event as a node change.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE workflow_node_briefs (
    node_id            TEXT PRIMARY KEY REFERENCES workflow_nodes (id) ON DELETE CASCADE,
    body               TEXT NOT NULL DEFAULT '',
    criteria_json      TEXT NOT NULL DEFAULT '[]',
    planned_files_json TEXT NOT NULL DEFAULT '[]',
    updated_at         TIMESTAMP NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_briefs_cdc_insert
AFTER INSERT ON workflow_node_briefs
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id WHERE n.id = NEW.node_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_briefs_cdc_update
AFTER UPDATE ON workflow_node_briefs
WHEN OLD.body IS NOT NEW.body
    OR OLD.criteria_json IS NOT NEW.criteria_json
    OR OLD.planned_files_json IS NOT NEW.planned_files_json
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id WHERE n.id = NEW.node_id;
END;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS workflow_node_briefs_cdc_update;
DROP TRIGGER IF EXISTS workflow_node_briefs_cdc_insert;
DROP TABLE IF EXISTS workflow_node_briefs;
-- +goose StatementEnd
