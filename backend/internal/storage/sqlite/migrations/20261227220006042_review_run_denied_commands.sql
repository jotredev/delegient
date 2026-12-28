-- +goose Up
-- How many commands a review pass was denied, and the label of each kind (a
-- known program and subcommand, never command text). Passes recorded before
-- this read as none.
ALTER TABLE review_run ADD COLUMN denied_command_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE review_run ADD COLUMN denied_commands TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE review_run DROP COLUMN denied_commands;
ALTER TABLE review_run DROP COLUMN denied_command_count;
