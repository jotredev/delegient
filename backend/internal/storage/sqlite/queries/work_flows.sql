-- name: GetWorkFlow :one
SELECT * FROM work_flows WHERE pr_url = ?;

-- name: UpsertWorkFlow :exec
INSERT INTO work_flows (pr_url, project_id, session_id, sent_feedback, fix_head_sha, fix_number, fix_issue, fix_requested_at, ci_fixes, ready_notified, stop_key, merge_attempt_sha, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (pr_url) DO UPDATE SET
    project_id = excluded.project_id,
    session_id = excluded.session_id,
    sent_feedback = excluded.sent_feedback,
    fix_head_sha = excluded.fix_head_sha,
    fix_number = excluded.fix_number,
    fix_issue = excluded.fix_issue,
    fix_requested_at = excluded.fix_requested_at,
    ci_fixes = excluded.ci_fixes,
    ready_notified = excluded.ready_notified,
    stop_key = excluded.stop_key,
    merge_attempt_sha = excluded.merge_attempt_sha,
    updated_at = excluded.updated_at;

-- name: MarkWorkflowNodeAddedByDelegient :exec
UPDATE workflow_nodes SET added_by_delegient = 1 WHERE plan_id = ? AND sub_issue_number = ?;

-- name: ListDelegientAddedNodes :many
SELECT sub_issue_number FROM workflow_nodes WHERE plan_id = ? AND added_by_delegient = 1;
