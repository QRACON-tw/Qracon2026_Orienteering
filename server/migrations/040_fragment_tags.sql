-- 13 venue fragments, each tied to one printed QR code. They are scanned like posters (…/p/?t=SERIAL).
CREATE TABLE IF NOT EXISTS fragment_tags (
    serial TEXT PRIMARY KEY CHECK (serial ~ '^[0-9A-HJKMNP-TV-Z]{10}$'),
    fragment_id SMALLINT NOT NULL UNIQUE REFERENCES nfc_fragment_definitions(id),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

INSERT INTO scoring_rules (id, label, points, category) VALUES ('fragment_scan', '會場碎片', 5, 'physical')
ON CONFLICT (id) DO NOTHING;
