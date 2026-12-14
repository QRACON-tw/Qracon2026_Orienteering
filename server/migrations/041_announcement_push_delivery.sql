CREATE TABLE announcement_push_deliveries (
    announcement_id TEXT NOT NULL REFERENCES announcements(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL REFERENCES push_subscriptions(endpoint) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    attempts INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (announcement_id, endpoint)
);

CREATE INDEX idx_announcement_push_delivery_due ON announcement_push_deliveries (next_attempt_at);
CREATE INDEX idx_announcement_push_delivery_endpoint ON announcement_push_deliveries (endpoint);
