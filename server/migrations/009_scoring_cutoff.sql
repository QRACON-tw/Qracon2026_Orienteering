-- Seed the fixed event cutoff for new installations without replacing an
-- operator-configured value.
INSERT INTO config (key, value)
VALUES ('scoring.cutoff_at', to_jsonb('2026-12-13T17:00:00+08:00'::text))
ON CONFLICT (key) DO NOTHING;
