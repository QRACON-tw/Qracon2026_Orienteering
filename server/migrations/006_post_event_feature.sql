-- Persist the administrator-controlled post-event feature switch.
CREATE TABLE post_event_feature (
    singleton_id SMALLINT PRIMARY KEY CHECK (singleton_id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    updated_by TEXT REFERENCES users(id),
    updated_at TIMESTAMPTZ,
    CHECK ((updated_by IS NULL AND updated_at IS NULL)
        OR (updated_by IS NOT NULL AND updated_at IS NOT NULL))
);

INSERT INTO post_event_feature (singleton_id, enabled)
VALUES (1, FALSE);
