-- Additive score ledger and audit tables required by the physical task scan
-- write path. This still does not constitute the complete application schema.

CREATE TABLE config (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE score_events (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    rule_id TEXT NOT NULL REFERENCES scoring_rules(id),
    points INTEGER NOT NULL,
    slot_id TEXT,
    ref_type TEXT,
    ref_id TEXT,
    dedupe_key TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'void')),
    reason TEXT,
    actor_id TEXT,
    reverses_event_id TEXT UNIQUE REFERENCES score_events(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_score_events_user_rule_status
    ON score_events (user_id, rule_id, status, created_at);

CREATE TABLE audit_log (
    id TEXT PRIMARY KEY,
    actor_id TEXT,
    action TEXT NOT NULL,
    target TEXT,
    before_state JSONB,
    after_state JSONB,
    ip INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
