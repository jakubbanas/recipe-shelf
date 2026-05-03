CREATE TABLE IF NOT EXISTS recipes (
    id             TEXT NOT NULL PRIMARY KEY,
    url            TEXT NOT NULL,
    normalized_url TEXT NOT NULL UNIQUE,
    status         TEXT NOT NULL DEFAULT 'queued'
                       CHECK(status IN ('queued', 'processing', 'ready', 'failed')),
    source_type    TEXT NOT NULL,
    title          TEXT,
    summary        TEXT,
    image_url      TEXT,
    ingredients    TEXT,
    steps          TEXT,
    site_name      TEXT,
    extracted_at   TEXT,
    error_message  TEXT,
    pinned         INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_recipes_status     ON recipes (status);
CREATE INDEX IF NOT EXISTS idx_recipes_pinned     ON recipes (pinned DESC);
CREATE INDEX IF NOT EXISTS idx_recipes_created_at ON recipes (created_at DESC)
