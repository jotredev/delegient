-- +goose Up
-- +goose StatementBegin
-- branch_cleanup remembers, per merged pull request, whether its branches are
-- dealt with and whether the orchestrator was already told what stayed.
CREATE TABLE branch_cleanup (
    pr_url     TEXT PRIMARY KEY,
    done       BOOLEAN NOT NULL DEFAULT FALSE,
    notified   BOOLEAN NOT NULL DEFAULT FALSE,
    notice     TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMP NOT NULL
);
-- session_created_branch is the local branch a session's spawn created. A
-- session without a row may have reused a branch that was already there.
CREATE TABLE session_created_branch (
    session_id TEXT PRIMARY KEY REFERENCES sessions (id) ON DELETE CASCADE,
    branch     TEXT NOT NULL
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE session_created_branch;
DROP TABLE branch_cleanup;
-- +goose StatementEnd
