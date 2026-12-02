-- 2026-12-01: 15 posters (quantum guide topics 01-15) each carry an NFC tag (…/p/<serial>). Tapping one
-- unlocks that topic in the encyclopedia once per attendee for 10 QXP; a PART unlocks when all its posters are
-- collected (computed on the client from the scans).
CREATE TABLE poster_tags (
    serial TEXT PRIMARY KEY CHECK (serial ~ '^[0-9A-HJKMNP-TV-Z]{10}$'),
    poster_id TEXT NOT NULL CHECK (poster_id ~ '^(0[1-9]|1[0-5])$'),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_poster_tags_poster ON poster_tags(poster_id);

CREATE TABLE poster_scans (
    user_id TEXT NOT NULL REFERENCES users(id),
    poster_id TEXT NOT NULL,
    scanned_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (user_id, poster_id)
);

INSERT INTO scoring_rules (id, label, points, category) VALUES ('poster_scan', '海報收集', 10, 'physical')
ON CONFLICT (id) DO NOTHING;
