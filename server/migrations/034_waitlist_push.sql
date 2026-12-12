-- Waitlist for limited events, in-site notifications and Web Push subscriptions.
-- "confirmed" holds a seat; "waitlist" waits in sign-up order; "no_show" was marked absent by staff and freed the seat.
ALTER TABLE signup_events ADD COLUMN waitlist_capacity INTEGER NOT NULL DEFAULT 0 CHECK (waitlist_capacity >= 0);
ALTER TABLE signups ADD COLUMN status TEXT NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'waitlist', 'no_show'));
ALTER TABLE signups ADD COLUMN promoted_at TIMESTAMPTZ;
ALTER TABLE signups ADD COLUMN reminded_at TIMESTAMPTZ;
CREATE INDEX idx_signups_event_status ON signups(event_id, status, created_at);
UPDATE signup_events SET waitlist_capacity = 10 WHERE id = 'nvidia-workshop';

CREATE TABLE notifications (
    id BIGSERIAL PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    read_at TIMESTAMPTZ
);
CREATE INDEX idx_notifications_user ON notifications(user_id, id DESC);

CREATE TABLE push_subscriptions (
    endpoint TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    p256dh TEXT NOT NULL,
    auth TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    last_ok_at TIMESTAMPTZ
);
CREATE INDEX idx_push_subscriptions_user ON push_subscriptions(user_id);
