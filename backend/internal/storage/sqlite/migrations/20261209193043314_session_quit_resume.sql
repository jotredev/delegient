-- +goose Up
-- Sessions that were doing orchestrated work when the desktop app quit. The
-- quit stops their agents; the next boot resumes the ones listed here, then
-- clears the list, so a worker the person stopped on purpose stays stopped.
CREATE TABLE session_quit_resume (
    session_id TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE session_quit_resume;
