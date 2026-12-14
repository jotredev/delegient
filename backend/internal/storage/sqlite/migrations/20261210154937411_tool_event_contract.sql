-- The tool-event contract (issue #51, step 0): every harness reports a tool call
-- in one shape (domain.ToolEvent), so the table learns the kinds the first
-- Claude-only version could not hold and the contract fields it never kept.
--
-- kind gains read, edit, search, web, subagent and other (a file read or edit was
-- the single kind "tool"; rows of that kind stay valid). SQLite cannot alter a
-- CHECK, so the table is rebuilt. The new columns are nullable and are not
-- backfilled: NULL means the row predates the contract.
--   harness      the agent that made the call
--   source       hook | transcript | chat
--   tool_name    the tool as the harness named it (name stays the display name)
--   mcp_tool     the tool part of an MCP call (mcp_server is the server part)
--   status       running | ok | failed | unknown
--   time_origin  harness | received: whose clock started_at/ended_at come from
-- Nothing here stores a tool's input or output beyond what the table kept before.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE session_tool_calls_next (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id     TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    tool_use_id    TEXT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN ('command', 'skill', 'mcp', 'tool', 'read', 'edit', 'search', 'web', 'subagent', 'other')),
    name           TEXT NOT NULL DEFAULT '',
    mcp_server     TEXT NOT NULL DEFAULT '',
    summary        TEXT NOT NULL DEFAULT '',
    command        TEXT NOT NULL DEFAULT '',
    output_excerpt TEXT NOT NULL DEFAULT '',
    exit_code      INTEGER,
    failed         INTEGER NOT NULL DEFAULT 0,
    started_at     TIMESTAMP NOT NULL,
    ended_at       TIMESTAMP,
    file_path      TEXT NOT NULL DEFAULT '',
    response_bytes INTEGER,
    in_subagent    INTEGER NOT NULL DEFAULT 0,
    harness        TEXT,
    source         TEXT CHECK (source IS NULL OR source IN ('hook', 'transcript', 'chat')),
    tool_name      TEXT,
    mcp_tool       TEXT,
    status         TEXT CHECK (status IS NULL OR status IN ('running', 'ok', 'failed', 'unknown')),
    time_origin    TEXT CHECK (time_origin IS NULL OR time_origin IN ('harness', 'received')),
    UNIQUE (session_id, tool_use_id)
);
INSERT INTO session_tool_calls_next (id, session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path, response_bytes, in_subagent)
SELECT id, session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path, response_bytes, in_subagent
FROM session_tool_calls;
DROP TABLE session_tool_calls;
ALTER TABLE session_tool_calls_next RENAME TO session_tool_calls;
CREATE INDEX idx_session_tool_calls_session_started ON session_tool_calls (session_id, started_at DESC, id DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE session_tool_calls_previous (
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
    file_path      TEXT NOT NULL DEFAULT '',
    response_bytes INTEGER,
    in_subagent    INTEGER NOT NULL DEFAULT 0,
    UNIQUE (session_id, tool_use_id)
);
INSERT INTO session_tool_calls_previous (id, session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path, response_bytes, in_subagent)
SELECT id, session_id, tool_use_id, CASE WHEN kind IN ('read', 'edit') THEN 'tool' ELSE kind END, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path, response_bytes, in_subagent
FROM session_tool_calls
WHERE kind IN ('command', 'skill', 'mcp', 'tool', 'read', 'edit');
DROP TABLE session_tool_calls;
ALTER TABLE session_tool_calls_previous RENAME TO session_tool_calls;
CREATE INDEX idx_session_tool_calls_session_started ON session_tool_calls (session_id, started_at DESC, id DESC);
-- +goose StatementEnd
