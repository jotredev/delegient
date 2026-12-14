-- Prompts delivered to a session's agent (issue #44, gap G2; part of #19).
--
-- The workflow detail panels show the exact text an orchestrator or worker
-- received: the standing instructions Delegient composed (role rules, project
-- rules, settings, repo context), the task prompt, and every later correction
-- with who sent it. It is an append-only log of what Delegient delivered;
-- nothing here is a status. Rows go with the session.
--
-- Only Delegient-composed text and the prompts people or agents sent are
-- stored; environment values never are.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE session_delivered_prompts (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('system', 'task', 'correction')),
    origin     TEXT NOT NULL DEFAULT '' CHECK (origin IN ('', 'delegient', 'orchestrator', 'reviewer', 'person', 'automation')),
    text       TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL
);
CREATE INDEX idx_session_delivered_prompts_session ON session_delivered_prompts (session_id, id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS session_delivered_prompts;
-- +goose StatementEnd
