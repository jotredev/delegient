-- name: InsertSessionDeliveredPrompt :exec
INSERT INTO session_delivered_prompts (session_id, role, origin, text, created_at, review_round)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListSessionDeliveredPrompts :many
SELECT id, session_id, role, origin, text, created_at, review_round
FROM session_delivered_prompts WHERE session_id = ? ORDER BY id;
