-- name: UpsertSessionToolCall :exec
INSERT INTO session_tool_calls (session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path, response_bytes, in_subagent)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (session_id, tool_use_id) DO UPDATE SET
    name           = CASE WHEN excluded.name <> '' THEN excluded.name ELSE session_tool_calls.name END,
    mcp_server     = CASE WHEN excluded.mcp_server <> '' THEN excluded.mcp_server ELSE session_tool_calls.mcp_server END,
    summary        = CASE WHEN excluded.summary <> '' THEN excluded.summary ELSE session_tool_calls.summary END,
    command        = CASE WHEN excluded.command <> '' THEN excluded.command ELSE session_tool_calls.command END,
    file_path      = CASE WHEN excluded.file_path <> '' THEN excluded.file_path ELSE session_tool_calls.file_path END,
    output_excerpt = CASE WHEN excluded.output_excerpt <> '' THEN excluded.output_excerpt ELSE session_tool_calls.output_excerpt END,
    exit_code      = COALESCE(excluded.exit_code, session_tool_calls.exit_code),
    failed         = CASE WHEN excluded.failed <> 0 OR session_tool_calls.failed <> 0 THEN 1 ELSE 0 END,
    started_at     = CASE WHEN excluded.started_at < session_tool_calls.started_at THEN excluded.started_at ELSE session_tool_calls.started_at END,
    ended_at       = COALESCE(excluded.ended_at, session_tool_calls.ended_at),
    response_bytes = COALESCE(excluded.response_bytes, session_tool_calls.response_bytes),
    in_subagent    = CASE WHEN excluded.in_subagent <> 0 OR session_tool_calls.in_subagent <> 0 THEN 1 ELSE 0 END;

-- name: ListSessionToolCalls :many
SELECT id, session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path
FROM session_tool_calls
WHERE session_id = sqlc.arg(session_id)
  AND ((sqlc.arg(kind) = '' AND kind <> 'tool') OR kind = sqlc.arg(kind))
  AND (sqlc.arg(use_before) = 0 OR started_at < sqlc.arg(before))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListChatToolCallActivities :many
SELECT a.id, a.kind, a.status, a.summary, a.detail_json, a.command_output, a.command_output_truncated, a.created_at, a.updated_at
FROM conversation_activities a
JOIN conversations c ON c.id = a.conversation_id
WHERE (c.session_id = sqlc.arg(session_id) OR c.current_session_id = sqlc.arg(session_id))
  AND a.kind IN ('command', 'mcp_tool')
  AND (sqlc.arg(use_before) = 0 OR a.created_at < sqlc.arg(before))
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListSessionFileCalls :many
SELECT id, session_id, tool_use_id, kind, name, mcp_server, summary, command, output_excerpt, exit_code, failed, started_at, ended_at, file_path
FROM session_tool_calls
WHERE session_id = sqlc.arg(session_id)
  AND kind = 'tool'
  AND (sqlc.arg(use_before) = 0 OR started_at < sqlc.arg(before))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListSessionCallsForMCPUsage :many
-- Every call a session's main agent made, oldest first, with the facts the MCP
-- usage estimate needs: when it ran, which kind and server, and how big the
-- response was. No command text, output or path leaves the table.
SELECT kind, mcp_server, failed, started_at, ended_at, response_bytes, in_subagent
FROM session_tool_calls
WHERE session_id = sqlc.arg(session_id)
ORDER BY started_at, id;
