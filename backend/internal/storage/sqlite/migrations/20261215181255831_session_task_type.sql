-- +goose Up
ALTER TABLE sessions ADD COLUMN task_type TEXT
    CHECK (task_type IS NULL OR task_type IN ('feat','fix','refactor','docs','chore','test'));

-- +goose Down
ALTER TABLE sessions DROP COLUMN task_type;
