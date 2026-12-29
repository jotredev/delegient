-- +goose Up
-- A project can have several live orchestrators, each with its own chat. A
-- project-scoped conversation is now unique per owning session instead of per
-- project. Existing rows are unchanged: current_session_id already names the
-- orchestrator that holds each project's conversation, so it keeps it.
DROP INDEX IF EXISTS idx_conversations_project_scope;
CREATE UNIQUE INDEX IF NOT EXISTS idx_conversations_project_owner ON conversations(current_session_id)
    WHERE scope = 'project';

-- +goose Down
-- The one-per-project index cannot be restored once a project holds several
-- orchestrator conversations, so rolling back only drops the per-owner index;
-- upgrading again recreates it.
DROP INDEX IF EXISTS idx_conversations_project_owner;
