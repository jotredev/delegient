-- Approximate token use per MCP server (issue #49; part of #19).
--
-- An MCP call's response is never stored. The tool-use hook reports only its
-- size: response_bytes is the byte length of the response's text, and NULL when
-- the agent gave no response (a pre-tool-use signal, a failed call, a harness
-- that does not report it). in_subagent marks a call a subagent made: its
-- tokens land in the subagent's own context, not the session's, so the
-- estimate does not correlate it with the session's usage events.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE session_tool_calls ADD COLUMN response_bytes INTEGER;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE session_tool_calls ADD COLUMN in_subagent INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE session_tool_calls DROP COLUMN in_subagent;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE session_tool_calls DROP COLUMN response_bytes;
-- +goose StatementEnd
