-- Collaborative notes (docs/12 §5). Clients exchange opaque Yjs updates; the
-- server stores them in order and relays them by sequence number.
CREATE TABLE note_updates (
    seq BIGSERIAL PRIMARY KEY,
    station_id TEXT NOT NULL REFERENCES stations(id),
    user_id TEXT NOT NULL REFERENCES users(id),
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_note_updates_station_seq ON note_updates(station_id, seq);

CREATE TABLE note_edit_minutes (
    user_id TEXT NOT NULL REFERENCES users(id),
    station_id TEXT NOT NULL REFERENCES stations(id),
    minute TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, station_id, minute)
);

INSERT INTO config (key, value) VALUES ('notes.public', 'false') ON CONFLICT (key) DO NOTHING;

INSERT INTO scoring_rules (id, label, points, category)
VALUES ('note_contribution', '共編筆記', 5, 'web')
ON CONFLICT (id) DO NOTHING;
