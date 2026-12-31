-- The person's priority order of a project's ideas (issue #168, part of #152):
-- lower positions come first. It is not activity, so it never moves updated_at.
-- Existing ideas keep the order the wall was already showing.

-- +goose Up
ALTER TABLE planning_ideas ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
UPDATE planning_ideas SET position = (
    SELECT COUNT(*) FROM planning_ideas AS other
    WHERE other.project_id = planning_ideas.project_id
      AND (other.updated_at > planning_ideas.updated_at
        OR (other.updated_at = planning_ideas.updated_at AND other.id <= planning_ideas.id))
);

-- +goose Down
ALTER TABLE planning_ideas DROP COLUMN position;
