-- +goose Up
-- The commit and PR attribution beta is retired: sessions no longer add
-- anything to commits or PRs, so neither the setting nor the per-session
-- choice has a reader.
DROP TABLE session_commit_attribution;
ALTER TABLE app_settings DROP COLUMN commit_attribution;

-- +goose Down
ALTER TABLE app_settings ADD COLUMN commit_attribution INTEGER NOT NULL DEFAULT 0
    CHECK (commit_attribution IN (0, 1));

CREATE TABLE session_commit_attribution (
    session_id TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    co_author  TEXT NOT NULL
);

ALTER TABLE session_commit_attribution ADD COLUMN pr_footer INTEGER
    CHECK (pr_footer IN (0, 1));
