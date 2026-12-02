-- Support stable, bounded administrator browsing of the scoring ledger.
CREATE INDEX idx_score_events_admin_created_id
    ON score_events (created_at DESC, id DESC);

CREATE INDEX idx_score_events_user_created_id
    ON score_events (user_id, created_at DESC, id DESC);
