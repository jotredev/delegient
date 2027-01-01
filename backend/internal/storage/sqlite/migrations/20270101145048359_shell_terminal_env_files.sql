-- +goose Up
-- The terminal was opened with the project's .env values, so agents may not
-- read or type into it. Only the flag is stored, never a value.
ALTER TABLE shell_terminals ADD COLUMN env_files BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE shell_terminals DROP COLUMN env_files;
