-- Append-only settlement revisions and the immutable ticket roster selected
-- when an administrator starts the drawing process.

INSERT INTO config (key, value)
VALUES ('game.level_task_thresholds', '{"S":3,"SS":5,"SSS":7}'::jsonb)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE settlement_snapshots (
    id TEXT PRIMARY KEY,
    version BIGINT GENERATED ALWAYS AS IDENTITY UNIQUE,
    status TEXT NOT NULL DEFAULT 'ready' CHECK (status IN ('ready', 'locked')),
    cutoff_at TIMESTAMPTZ NOT NULL,
    score_event_count BIGINT NOT NULL CHECK (score_event_count >= 0),
    source_fingerprint CHAR(32) NOT NULL,
    attendee_count BIGINT NOT NULL DEFAULT 0 CHECK (attendee_count >= 0),
    ticket_count BIGINT NOT NULL DEFAULT 0 CHECK (ticket_count >= 0),
    supersedes_id TEXT REFERENCES settlement_snapshots(id),
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    locked_by TEXT REFERENCES users(id),
    locked_at TIMESTAMPTZ,
    CHECK ((status = 'ready' AND locked_by IS NULL AND locked_at IS NULL)
        OR (status = 'locked' AND locked_by IS NOT NULL AND locked_at IS NOT NULL))
);

CREATE TABLE settlement_snapshot_users (
    snapshot_id TEXT NOT NULL REFERENCES settlement_snapshots(id),
    user_id TEXT NOT NULL REFERENCES users(id),
    qxp BIGINT NOT NULL CHECK (qxp >= 0),
    qualifying_activity_count INTEGER NOT NULL CHECK (qualifying_activity_count >= 0),
    level TEXT NOT NULL CHECK (level IN ('Q', 'S', 'SS', 'SSS')),
    lottery_ticket_count BIGINT NOT NULL CHECK (lottery_ticket_count >= 0),
    PRIMARY KEY (snapshot_id, user_id)
);

CREATE INDEX idx_settlement_snapshots_created
    ON settlement_snapshots (version DESC);

CREATE TABLE lottery_snapshot_tickets (
    snapshot_id TEXT NOT NULL REFERENCES settlement_snapshots(id),
    user_id TEXT NOT NULL REFERENCES users(id),
    ticket_number BIGINT NOT NULL CHECK (ticket_number > 0),
    PRIMARY KEY (snapshot_id, user_id, ticket_number),
    FOREIGN KEY (snapshot_id, user_id)
        REFERENCES settlement_snapshot_users(snapshot_id, user_id)
);

CREATE TABLE lottery_draw_locks (
    singleton TEXT PRIMARY KEY CHECK (singleton = 'lottery'),
    snapshot_id TEXT NOT NULL UNIQUE REFERENCES settlement_snapshots(id),
    locked_by TEXT NOT NULL REFERENCES users(id),
    locked_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
