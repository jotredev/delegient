-- name: InsertPlanningChat :exec
INSERT INTO planning_chats (session_id, project_id, locale, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (session_id) DO NOTHING;

-- name: GetPlanningChatLocale :one
SELECT locale FROM planning_chats WHERE session_id = ?;

-- name: InsertPlanningIdea :exec
INSERT INTO planning_ideas (
    id, project_id, chat_session_id, title, summary, body, locale, version, author, complete, created_at, updated_at, position
) VALUES (
    sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(chat_session_id), sqlc.arg(title), sqlc.arg(summary), sqlc.arg(body),
    sqlc.arg(locale), sqlc.arg(version), sqlc.arg(author), sqlc.arg(complete), sqlc.arg(created_at), sqlc.arg(updated_at),
    (SELECT COALESCE(MAX(p.position), 0) + 1 FROM planning_ideas p WHERE p.project_id = sqlc.arg(project_id))
);

-- name: GetPlanningIdea :one
SELECT * FROM planning_ideas WHERE id = ?;

-- name: ListPlanningIdeas :many
SELECT * FROM planning_ideas WHERE project_id = ? ORDER BY position, id;

-- name: ListPlanningIdeaPositions :many
SELECT id, position FROM planning_ideas WHERE project_id = ? ORDER BY position, id;

-- name: SetPlanningIdeaPosition :exec
UPDATE planning_ideas SET position = ? WHERE id = ?;

-- name: UpdatePlanningIdeaDocument :execrows
UPDATE planning_ideas
SET title = sqlc.arg(title), summary = sqlc.arg(summary), body = sqlc.arg(body),
    version = version + 1, author = sqlc.arg(author), complete = sqlc.arg(complete),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version);

-- name: TouchPlanningIdea :exec
UPDATE planning_ideas SET updated_at = ? WHERE id = ?;

-- name: SetPlanningIdeaDone :execrows
UPDATE planning_ideas SET done_at = sqlc.narg(done_at), updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: SetPlanningIdeaIssue :execrows
UPDATE planning_ideas
SET issue_provider = sqlc.arg(issue_provider), issue_repo = sqlc.arg(issue_repo),
    issue_number = sqlc.arg(issue_number), issue_url = sqlc.arg(issue_url),
    issue_closed_at = sqlc.narg(issue_closed_at), issue_requested_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: SetPlanningIdeaIssueClosed :execrows
UPDATE planning_ideas SET issue_closed_at = sqlc.narg(issue_closed_at) WHERE id = sqlc.arg(id);

-- name: ClaimPlanningIdeaIssueRequest :execrows
UPDATE planning_ideas SET issue_requested_at = sqlc.arg(issue_requested_at)
WHERE id = sqlc.arg(id) AND issue_number = 0 AND issue_requested_at IS NULL;

-- name: ReleasePlanningIdeaIssueRequest :exec
UPDATE planning_ideas SET issue_requested_at = NULL WHERE id = ?;

-- name: DeletePlanningIdea :execrows
DELETE FROM planning_ideas WHERE id = ?;

-- name: DeletePlanningProjectIdeas :exec
DELETE FROM planning_ideas WHERE project_id = ?;

-- name: InsertPlanningIdeaVersion :exec
INSERT INTO planning_idea_versions (idea_id, version, title, summary, body, author, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListPlanningIdeaVersions :many
SELECT * FROM planning_idea_versions WHERE idea_id = ? ORDER BY version DESC;

-- name: InsertPlanningQuestion :exec
INSERT INTO planning_questions (id, idea_id, text, options, asked_at) VALUES (?, ?, ?, ?, ?);

-- name: GetPlanningQuestion :one
SELECT * FROM planning_questions WHERE id = ? AND idea_id = ?;

-- name: ListPlanningQuestions :many
SELECT * FROM planning_questions WHERE idea_id = ? ORDER BY asked_at, id;

-- name: ListPlanningProjectQuestions :many
SELECT q.* FROM planning_questions q
JOIN planning_ideas i ON i.id = q.idea_id
WHERE i.project_id = ?
ORDER BY q.asked_at, q.id;

-- name: AnswerPlanningQuestion :execrows
UPDATE planning_questions
SET answer = sqlc.arg(answer), answered_at = sqlc.arg(answered_at), needs_delivery = sqlc.arg(needs_delivery)
WHERE id = sqlc.arg(id) AND answered_at IS NULL;

-- name: MarkPlanningAnswerDelivered :exec
UPDATE planning_questions SET delivered_at = ? WHERE id = ? AND delivered_at IS NULL;

-- name: ListUndeliveredPlanningAnswers :many
SELECT * FROM planning_questions WHERE needs_delivery = TRUE AND delivered_at IS NULL ORDER BY answered_at, id;

-- name: DeletePlanningQuestion :execrows
DELETE FROM planning_questions WHERE id = ? AND idea_id = ?;

-- name: InsertPlanningLaunch :exec
INSERT INTO planning_idea_launches (id, idea_id, target, orchestrator_session_id, request_id, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: BindPlanningLaunch :exec
UPDATE planning_idea_launches SET orchestrator_session_id = sqlc.arg(session_id)
WHERE id = sqlc.arg(id) AND orchestrator_session_id = '';

-- name: BindPlanningLaunchesOfSession :exec
-- The launches waiting for the session being deleted, which takes with it the
-- client request id that names them.
UPDATE planning_idea_launches SET orchestrator_session_id = sqlc.arg(session_id)
WHERE orchestrator_session_id = '' AND EXISTS (
    SELECT 1 FROM planning_ideas i JOIN sessions s ON s.project_id = i.project_id
    WHERE i.id = planning_idea_launches.idea_id AND s.id = sqlc.arg(session_id)
        AND s.client_request_id = 'planning:' || i.project_id || ':' || planning_idea_launches.request_id
);

-- name: ListPlanningProjectLaunches :many
SELECT l.* FROM planning_idea_launches l
JOIN planning_ideas i ON i.id = l.idea_id
WHERE i.project_id = ?
ORDER BY l.created_at, l.rowid;

-- name: ListPlanningIdeaLaunches :many
SELECT * FROM planning_idea_launches WHERE idea_id = ? ORDER BY created_at, rowid;

-- name: MarkPlanningLaunchIntegrated :exec
UPDATE planning_idea_launches SET integrated_at = ? WHERE id = ? AND integrated_at IS NULL;

-- name: GetPlanningLaunchState :one
SELECT * FROM planning_launch_state WHERE launch_id = ?;

-- name: UpsertPlanningLaunchState :exec
INSERT INTO planning_launch_state (launch_id, plan_id, pending_workers) VALUES (?, ?, ?)
ON CONFLICT (launch_id) DO UPDATE SET plan_id = excluded.plan_id, pending_workers = excluded.pending_workers;

-- name: ListPlanningLaunchPRs :many
SELECT * FROM planning_launch_prs WHERE launch_id = ? ORDER BY url;

-- name: UpsertPlanningLaunchPR :exec
INSERT INTO planning_launch_prs (launch_id, url, number, merged, closed, is_final) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (launch_id, url) DO UPDATE SET number = excluded.number, merged = excluded.merged, closed = excluded.closed, is_final = excluded.is_final;

-- name: KeepPlanningLaunchPRs :exec
-- The pull requests of a launch's session that is about to be replaced or
-- deleted, seen or not by a sweep.
INSERT INTO planning_launch_prs (launch_id, url, number, merged, closed)
SELECT l.id, p.url, p.number, p.pr_state = 'merged', p.pr_state = 'closed'
FROM planning_idea_launches l
JOIN pr p ON p.session_id = l.orchestrator_session_id
WHERE l.orchestrator_session_id = sqlc.arg(from_id)
ON CONFLICT (launch_id, url) DO UPDATE SET
    merged = MAX(merged, excluded.merged), closed = excluded.closed AND NOT MAX(merged, excluded.merged);

-- name: ReassignPlanningLaunches :exec
UPDATE planning_idea_launches SET orchestrator_session_id = sqlc.arg(to_id)
WHERE orchestrator_session_id = sqlc.arg(from_id);

-- name: GetPlanningChatState :one
SELECT name_fixed, closed_implemented, queue_held FROM planning_chats WHERE session_id = ?;

-- name: SetPlanningChatNameFixed :exec
INSERT INTO planning_chats (session_id, project_id, created_at, name_fixed)
VALUES (?, ?, ?, TRUE)
ON CONFLICT (session_id) DO UPDATE SET name_fixed = TRUE;

-- name: SetPlanningChatClosedImplemented :exec
INSERT INTO planning_chats (session_id, project_id, created_at, closed_implemented)
VALUES (?, ?, ?, ?)
ON CONFLICT (session_id) DO UPDATE SET closed_implemented = excluded.closed_implemented;

-- name: SetPlanningChatQueueHeld :exec
INSERT INTO planning_chats (session_id, project_id, created_at, queue_held)
VALUES (?, ?, ?, ?)
ON CONFLICT (session_id) DO UPDATE SET queue_held = excluded.queue_held;
