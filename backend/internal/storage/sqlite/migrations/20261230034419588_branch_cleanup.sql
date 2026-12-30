-- +goose Up
-- +goose StatementBegin
-- branch_cleanup remembers, per merged pull request, whether its branches are
-- dealt with and whether the orchestrator was already told what stayed.
CREATE TABLE branch_cleanup (
    pr_url     TEXT PRIMARY KEY,
    done       BOOLEAN NOT NULL DEFAULT FALSE,
    notified   BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMP NOT NULL
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE branch_cleanup;
-- +goose StatementEnd
