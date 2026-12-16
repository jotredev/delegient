-- +goose Up
-- Branch names a task's generated-name renames replaced, other than the first
-- one (which sessions.temporary_branch keeps). A full-row write from a record
-- read before a later rename must not put such a name back on the row.
CREATE TABLE session_superseded_branches (
    session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    branch     TEXT NOT NULL,
    PRIMARY KEY (session_id, branch)
);

-- +goose Down
DROP TABLE session_superseded_branches;
