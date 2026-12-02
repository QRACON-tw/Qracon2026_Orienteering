-- Every write made by an admin or crew account through a protected API (full audit trail, 2026-12-02).
CREATE TABLE staff_actions (
    id BIGSERIAL PRIMARY KEY,
    actor_id TEXT NOT NULL,
    method TEXT NOT NULL,
    path TEXT NOT NULL,
    status INTEGER NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_staff_actions_time ON staff_actions(created_at DESC);
