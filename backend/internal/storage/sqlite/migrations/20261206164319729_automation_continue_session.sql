-- +goose Up
ALTER TABLE automations ADD COLUMN continue_session BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE automations DROP COLUMN continue_session;
