-- What a planning chat remembers about itself (issue #209): whether its name is
-- settled, by the person or by its first plan, and whether it was closed because
-- every one of its plans is implemented, so that unmarking one reopens it, and
-- whether that is what holds its queued messages back.

-- +goose Up
ALTER TABLE planning_chats ADD COLUMN name_fixed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE planning_chats ADD COLUMN closed_implemented BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE planning_chats ADD COLUMN queue_held BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE planning_chats DROP COLUMN queue_held;
ALTER TABLE planning_chats DROP COLUMN name_fixed;
ALTER TABLE planning_chats DROP COLUMN closed_implemented;
