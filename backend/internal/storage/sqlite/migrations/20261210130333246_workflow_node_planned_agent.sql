-- Planned agent, model and effort of a workflow node (issue #47; part of #19).
--
-- The orchestrator registers which agent, model and effort it plans for each
-- sub-issue. They are shown only while the node has no worker session; once a
-- worker is bound the session's real values win. A node without a row has no
-- plan. The table has no timestamp column on purpose: it is not a timestamp
-- repair target.
--
-- A change emits the same 'workflow_plan' change event as a node change.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE workflow_node_planned_agents (
    node_id TEXT PRIMARY KEY REFERENCES workflow_nodes (id) ON DELETE CASCADE,
    agent   TEXT NOT NULL DEFAULT '',
    model   TEXT NOT NULL DEFAULT '',
    effort  TEXT NOT NULL DEFAULT ''
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_planned_agents_cdc_insert
AFTER INSERT ON workflow_node_planned_agents
BEGIN
    INSERT INTO change_log (project_id, session_id, event_type, payload, created_at)
    SELECT p.project_id, p.orchestrator_session_id, 'session_updated',
        json_object('kind', 'workflow_plan', 'planId', p.id, 'projectId', p.project_id, 'issueNumber', p.issue_number),
        datetime('now')
    FROM workflow_nodes n JOIN workflow_plans p ON p.id = n.plan_id WHERE n.id = NEW.node_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER workflow_node_planned_agents_cdc_update
AFTER UPDATE ON workflow_node_planned_agents
WHEN OLD.agent IS NOT NEW.agent OR OLD.model IS NOT NEW.model OR OLD.effort IS NOT NEW.effort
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
DROP TRIGGER IF EXISTS workflow_node_planned_agents_cdc_update;
DROP TRIGGER IF EXISTS workflow_node_planned_agents_cdc_insert;
DROP TABLE IF EXISTS workflow_node_planned_agents;
-- +goose StatementEnd
