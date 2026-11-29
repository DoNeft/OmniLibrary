-- Server-wide settings (trash retention, upload limit, TLS mode...).
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
