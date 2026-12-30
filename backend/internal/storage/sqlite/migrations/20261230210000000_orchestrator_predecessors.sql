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

-- +goose Down
DROP TABLE orchestrator_predecessors;
