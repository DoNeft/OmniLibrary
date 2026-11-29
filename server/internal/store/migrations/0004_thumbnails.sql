-- When the previews of a media were last written: NULL while there are none.
-- It is the version of their URL and the base of their ETag.
ALTER TABLE media ADD COLUMN thumbs_at INTEGER;

-- Files stored before previews existed have never been probed.
INSERT OR IGNORE INTO jobs (type, media_id, created_at)
    SELECT 'probe', id, CAST(strftime('%s', 'now') AS INTEGER)
    FROM media WHERE status = 'pending' AND sha256 IS NOT NULL;
