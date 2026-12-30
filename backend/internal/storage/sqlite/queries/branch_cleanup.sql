-- name: GetBranchCleanup :one
SELECT * FROM branch_cleanup WHERE pr_url = ?;

-- name: SaveBranchCleanup :exec
INSERT INTO branch_cleanup (pr_url, done, notified, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (pr_url) DO UPDATE SET
    done = excluded.done,
    notified = excluded.notified,
    updated_at = excluded.updated_at;
