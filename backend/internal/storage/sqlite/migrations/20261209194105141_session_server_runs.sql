-- Servers the daemon started for a session (issue #32).
--
-- The preview server manager keeps one live run per session in memory. This
-- table keeps the history: every start and, when it ends, why. A row with
-- stopped_at NULL is a server believed to be running; daemon start closes the
-- ones whose process is gone with exit_reason 'daemon_restart'.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE session_server_runs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id  TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    port        INTEGER NOT NULL DEFAULT 0,
    url         TEXT NOT NULL DEFAULT '',
    command     TEXT NOT NULL DEFAULT '',
    started_at  TIMESTAMP NOT NULL,
    stopped_at  TIMESTAMP,
    exit_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_session_server_runs_session_started ON session_server_runs (session_id, started_at DESC, id DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE session_server_runs;
-- +goose StatementEnd
