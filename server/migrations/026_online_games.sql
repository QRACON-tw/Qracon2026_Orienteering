-- 量子邏輯閘 is played online inside the adventure site; it opens with the conference (not with a session).
INSERT INTO config (key, value) VALUES ('games.online_open_at', to_jsonb('2026-12-13T08:30:00+08:00'::text))
ON CONFLICT (key) DO NOTHING;
