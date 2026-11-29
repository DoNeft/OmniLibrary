-- External folders indexed in place; the server never modifies them.
CREATE TABLE sources (
    id                TEXT PRIMARY KEY,
    user_id           TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label             TEXT NOT NULL,
    path              TEXT NOT NULL, -- resolved (symbolic links followed) when added
    last_scan_at      INTEGER,
    allow_disk_delete INTEGER NOT NULL DEFAULT 0,
    UNIQUE (user_id, path)
);

-- rel_path is under the source folder (external) or under <data>/library
-- (managed), with forward slashes. Dates are Unix seconds.
CREATE TABLE media (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('image', 'gif', 'video')),
    mime          TEXT NOT NULL,
    origin        TEXT NOT NULL CHECK (origin IN ('managed', 'external')),
    source_id     TEXT REFERENCES sources(id) ON DELETE CASCADE,
    rel_path      TEXT NOT NULL,
    original_name TEXT NOT NULL,
    size_bytes    INTEGER NOT NULL,
    width         INTEGER,
    height        INTEGER,
    duration_ms   INTEGER,
    sha256        TEXT, -- NULL until an external file has been hashed
    taken_at      INTEGER,
    sort_date     INTEGER NOT NULL,
    added_at      INTEGER NOT NULL,
    file_mtime    INTEGER,
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'ready', 'failed', 'missing', 'excluded')),
    is_favorite   INTEGER NOT NULL DEFAULT 0,
    deleted_at    INTEGER,
    duplicate_of  TEXT REFERENCES media(id) ON DELETE SET NULL
);

-- One original per content: a second row with the same hash must point at the
-- first through duplicate_of. This index is what makes two simultaneous
-- uploads of the same file safe.
CREATE UNIQUE INDEX media_original ON media(user_id, sha256)
    WHERE sha256 IS NOT NULL AND duplicate_of IS NULL;
CREATE INDEX media_sha256 ON media(user_id, sha256);
CREATE UNIQUE INDEX media_source_path ON media(source_id, rel_path)
    WHERE source_id IS NOT NULL;

-- Persistent work queue. A finished job is deleted; a failed one stays, with
-- its error, for diagnosis. A job is about a media or a source, not both.
CREATE TABLE jobs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    type       TEXT NOT NULL,
    media_id   TEXT REFERENCES media(id) ON DELETE CASCADE,
    source_id  TEXT REFERENCES sources(id) ON DELETE CASCADE,
    state      TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'failed')),
    attempts   INTEGER NOT NULL DEFAULT 0,
    error      TEXT,
    created_at INTEGER NOT NULL
);

CREATE INDEX jobs_state ON jobs(state, id);
-- At most one live job per type and target: enqueueing twice is harmless.
CREATE UNIQUE INDEX jobs_live ON jobs(type, ifnull(media_id, source_id))
    WHERE state IN ('queued', 'running');
