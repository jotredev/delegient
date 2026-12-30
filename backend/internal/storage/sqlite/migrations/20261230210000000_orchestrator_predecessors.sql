-- +goose Up
-- Which orchestrator took over the chat of a retired one, so that deleting the
-- successor also deletes those it replaced. Replacements made before this table
-- are still told by what they left in the conversation.
CREATE TABLE orchestrator_predecessors (
    predecessor_session_id TEXT PRIMARY KEY REFERENCES sessions (id) ON DELETE CASCADE,
    successor_session_id   TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE
);

CREATE INDEX idx_orchestrator_predecessors_successor
    ON orchestrator_predecessors (successor_session_id);

-- The temporary name Delegient renamed a session's created branch from, empty
-- if it never did. The record names the branch as it is now.
ALTER TABLE session_created_branch ADD COLUMN renamed_from TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE session_created_branch DROP COLUMN renamed_from;
DROP TABLE orchestrator_predecessors;
