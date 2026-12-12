-- File reads and edits an agent makes (issue #44, gap G4; part of #19).
--
-- session_tool_calls already holds an agent's commands, skills and MCP calls.
-- File tools (Read, Edit, Write, ...) are recorded in the same table with kind
-- 'tool', the tool name in name and the path they touched in file_path. Only
-- the path is stored, never file content.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE session_tool_calls ADD COLUMN file_path TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE session_tool_calls DROP COLUMN file_path;
-- +goose StatementEnd
