-- Commands, skills and MCP calls an agent ran in a TUI session (issue #32).
--
-- Chat-mode sessions already keep these as conversation_activities rows; a TUI
-- agent only reports them through hooks, so they are recorded here. A PreToolUse
-- hook opens a row and the PostToolUse hook for the same tool_use_id closes it.
-- Only command text and a head+tail excerpt of a shell command's output are
-- stored, capped; other tools keep a name only and are not recorded at all.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE session_tool_calls (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id     TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    tool_use_id    TEXT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN ('command', 'skill', 'mcp', 'tool')),
    name           TEXT NOT NULL DEFAULT '',
    mcp_server     TEXT NOT NULL DEFAULT '',
    summary        TEXT NOT NULL DEFAULT '',
    command        TEXT NOT NULL DEFAULT '',
    output_excerpt TEXT NOT NULL DEFAULT '',
    exit_code      INTEGER,
    failed         INTEGER NOT NULL DEFAULT 0,
    started_at     TIMESTAMP NOT NULL,
    ended_at       TIMESTAMP,
    UNIQUE (session_id, tool_use_id)
);
CREATE INDEX idx_session_tool_calls_session_started ON session_tool_calls (session_id, started_at DESC, id DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE session_tool_calls;
-- +goose StatementEnd
