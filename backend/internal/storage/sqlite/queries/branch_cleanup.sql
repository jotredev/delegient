-- name: GetBranchCleanup :one
SELECT * FROM branch_cleanup WHERE pr_url = ?;

-- name: SaveBranchCleanup :exec
INSERT INTO branch_cleanup (pr_url, done, notified, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (pr_url) DO UPDATE SET
    done = excluded.done,
    notified = excluded.notified,
    updated_at = excluded.updated_at;

-- name: SaveBranchCleanupNotice :exec
INSERT INTO branch_cleanup (pr_url, notice, updated_at)
VALUES (?, ?, ?)
ON CONFLICT (pr_url) DO UPDATE SET
    notice = excluded.notice,
    updated_at = excluded.updated_at;

-- name: GetSessionCreatedBranch :one
SELECT branch FROM session_created_branch WHERE session_id = ?;

-- name: SetSessionCreatedBranch :exec
INSERT INTO session_created_branch (session_id, branch)
VALUES (?, ?)
ON CONFLICT (session_id) DO UPDATE SET branch = excluded.branch;
