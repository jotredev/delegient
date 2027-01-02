-- Correction rounds and automatic integration (issue #219).
--
-- work_flows keeps, per pull request, what Delegient already did for it, so a
-- restart or a repeated observation never launches, notifies or merges twice.
-- The round count is not here: it is derived from review_run.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE work_flows (
    pr_url            TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL,
    session_id        TEXT NOT NULL,
    sent_feedback     TEXT NOT NULL DEFAULT '{}',
    fix_head_sha      TEXT NOT NULL DEFAULT '',
    fix_number        INTEGER NOT NULL DEFAULT 0,
    fix_issue         INTEGER NOT NULL DEFAULT 0,
    fix_requested_at  TIMESTAMP,
    ci_fixes          INTEGER NOT NULL DEFAULT 0,
    ready_notified    INTEGER NOT NULL DEFAULT 0,
    stop_key          TEXT NOT NULL DEFAULT '',
    merge_attempt_sha TEXT NOT NULL DEFAULT '',
    updated_at        TIMESTAMP NOT NULL
);
-- +goose StatementEnd

-- A node Delegient added to a plan (a correction sub-issue) outlives the
-- orchestrator re-registering the plan without it.
-- +goose StatementBegin
ALTER TABLE workflow_nodes ADD COLUMN added_by_delegient INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- "Workers request a built-in review" became automatic review.
-- +goose StatementBegin
UPDATE projects
SET config = json_remove(json_set(config, '$.autoReview', json('true')), '$.workersRequestReview')
WHERE config IS NOT NULL AND json_valid(config) AND json_extract(config, '$.workersRequestReview') = 1;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE work_flows;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE workflow_nodes DROP COLUMN added_by_delegient;
-- +goose StatementEnd
