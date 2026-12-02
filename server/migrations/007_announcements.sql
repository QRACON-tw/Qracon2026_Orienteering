-- Authenticated announcement reading, staff publishing, and scheduled expiry.

CREATE TABLE announcements (
    id TEXT PRIMARY KEY,
    category TEXT,
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    body_markdown TEXT NOT NULL CHECK (length(body_markdown) BETWEEN 1 AND 49152),
    published_by TEXT NOT NULL REFERENCES users(id),
    published_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    unpublish_at TIMESTAMPTZ,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX idx_announcements_public_list
    ON announcements (is_pinned DESC, published_at DESC, id)
    WHERE is_published = TRUE;

CREATE INDEX idx_announcements_scheduled_unpublish
    ON announcements (unpublish_at, id)
    WHERE is_published = TRUE AND unpublish_at IS NOT NULL;
