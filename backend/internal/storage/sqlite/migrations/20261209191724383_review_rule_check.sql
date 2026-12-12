-- +goose Up
-- Per-run project rule checks. One row per run and rule, created pending when
-- the review run is created and settled when the reviewer submits. No CDC
-- trigger: the guarded completion transition updates review_run right after
-- the rule write and already emits review_run_updated.
CREATE TABLE review_rule_check (
    run_id      TEXT    NOT NULL REFERENCES review_run(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    rule_id     TEXT    NOT NULL,
    kind        TEXT    NOT NULL,
    source      TEXT    NOT NULL,
    source_line INTEGER NOT NULL DEFAULT 0,
    text        TEXT    NOT NULL,
    status      TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'passed', 'failed')),
    PRIMARY KEY (run_id, position),
    UNIQUE (run_id, rule_id)
);

-- +goose Down
DROP TABLE review_rule_check;
