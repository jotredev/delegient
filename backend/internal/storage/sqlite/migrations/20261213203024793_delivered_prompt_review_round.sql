-- The review round behind a reviewer's correction (issue #59; part of #19).
--
-- When the daemon delivers a reviewer's correction to a worker, it records the
-- round of the review run that asked for it, numbered as the workflow panels
-- number rounds. Only reviewer corrections carry a round; every other prompt,
-- and every prompt delivered before this migration, keeps it NULL. A missing
-- round is never inferred.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE session_delivered_prompts ADD COLUMN review_round INTEGER
    CHECK (review_round IS NULL OR (review_round >= 1 AND origin = 'reviewer'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE session_delivered_prompts DROP COLUMN review_round;
-- +goose StatementEnd
