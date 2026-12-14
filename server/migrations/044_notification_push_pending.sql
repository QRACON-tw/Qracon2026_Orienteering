-- A notification written straight to the database (e.g. a targeted private message) can ask for a phone push by
-- setting push_pending; the server sends it once and clears the flag.
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS push_pending boolean NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS idx_notifications_push_pending ON notifications (id) WHERE push_pending;
