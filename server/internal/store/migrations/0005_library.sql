-- Tags and albums. name_key is the lower-cased name: two tags of a user cannot
-- differ by case alone. Albums are flat and keep no order of their own: they
-- are listed with the same sorts as the library.
CREATE TABLE tags (
    id       TEXT PRIMARY KEY,
    user_id  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    name_key TEXT NOT NULL,
    color    TEXT NOT NULL,
    UNIQUE (user_id, name_key)
);

CREATE TABLE media_tags (
    media_id TEXT NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    tag_id   TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (media_id, tag_id)
) WITHOUT ROWID;
CREATE INDEX media_tags_tag ON media_tags(tag_id, media_id);

CREATE TABLE albums (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    cover_media_id TEXT REFERENCES media(id) ON DELETE SET NULL,
    created_at     INTEGER NOT NULL
);

CREATE TABLE album_media (
    album_id TEXT NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    media_id TEXT NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    added_at INTEGER NOT NULL,
    PRIMARY KEY (album_id, media_id)
) WITHOUT ROWID;
CREATE INDEX album_media_media ON album_media(media_id, album_id);

-- One index per sort of the library. deleted_at comes second so that the
-- library and the trash each read a contiguous range; id breaks ties, which
-- is what makes a cursor exact.
CREATE INDEX media_by_taken ON media(user_id, deleted_at, sort_date, id);
CREATE INDEX media_by_added ON media(user_id, deleted_at, added_at, id);
CREATE INDEX media_by_name  ON media(user_id, deleted_at, original_name COLLATE NOCASE, id);
CREATE INDEX media_by_size  ON media(user_id, deleted_at, size_bytes, id);

-- What a slideshow may show, as a covering index: Random reads every id of
-- this set to shuffle it, and must not visit the table for each one.
CREATE INDEX media_slideshow ON media(user_id, id)
    WHERE status = 'ready' AND deleted_at IS NULL AND duplicate_of IS NULL;
