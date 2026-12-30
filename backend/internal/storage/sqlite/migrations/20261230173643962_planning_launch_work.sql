-- What each launched idea's orchestrator produced. Kept with the launch, so it
-- outlives a deleted orchestrator and goes away with the idea.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE planning_launch_state (
    launch_id       TEXT PRIMARY KEY REFERENCES planning_idea_launches (id) ON DELETE CASCADE,
    plan_id         TEXT NOT NULL DEFAULT '',
    -- Workers last seen with no pull request yet.
    pending_workers TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(pending_workers))
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE planning_launch_prs (
    launch_id TEXT NOT NULL REFERENCES planning_idea_launches (id) ON DELETE CASCADE,
    url       TEXT NOT NULL,
    number    INTEGER NOT NULL DEFAULT 0,
    merged    BOOLEAN NOT NULL DEFAULT FALSE,
    closed    BOOLEAN NOT NULL DEFAULT FALSE,
    -- The plan's final pull request, which alone decides a planned launch.
    is_final  BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (launch_id, url)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE planning_launch_prs;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE planning_launch_state;
-- +goose StatementEnd
