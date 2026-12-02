-- Personal per-station reflections (docs/12 §5A). QXP is tiered by the
-- non-whitespace character count of the latest version before the cutoff.
CREATE TABLE reflections (
    user_id TEXT NOT NULL REFERENCES users(id),
    station_id TEXT NOT NULL REFERENCES stations(id),
    body TEXT NOT NULL,
    char_count INTEGER NOT NULL CHECK (char_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, station_id)
);

INSERT INTO scoring_rules (id, label, points, category)
VALUES ('reflection_words', '個人心得', 10, 'web')
ON CONFLICT (id) DO NOTHING;
