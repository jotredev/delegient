-- name: MarkSessionQuitResume :exec
INSERT INTO session_quit_resume (session_id) VALUES (?)
ON CONFLICT(session_id) DO NOTHING;

-- name: ListSessionQuitResume :many
SELECT session_id FROM session_quit_resume ORDER BY session_id;

-- name: ClearSessionQuitResume :exec
DELETE FROM session_quit_resume;
