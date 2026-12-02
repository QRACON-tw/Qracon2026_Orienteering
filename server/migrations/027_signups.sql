-- Sign-ups for limited events: NVIDIA workshop (pre-registration on the sign-up site, first come first served)
-- and the lab tours (registered on the day inside the game, one tour per person).
CREATE TABLE signup_events (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('lab', 'workshop')),
    grp TEXT NOT NULL,
    title TEXT NOT NULL,
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    place TEXT NOT NULL DEFAULT '',
    capacity INTEGER NOT NULL CHECK (capacity >= 0),
    opens_at TIMESTAMPTZ NOT NULL,
    closes_at TIMESTAMPTZ,
    note TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE signups (
    event_id TEXT NOT NULL REFERENCES signup_events(id) ON DELETE CASCADE,
    grp TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id),
    source TEXT NOT NULL CHECK (source IN ('site', 'game', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (event_id, user_id)
);
-- One session per group per person (e.g. only one lab tour).
CREATE UNIQUE INDEX uniq_signups_user_group ON signups(user_id, grp);
CREATE INDEX idx_signups_event ON signups(event_id);

INSERT INTO signup_events (id, kind, grp, title, starts_at, ends_at, place, capacity, opens_at, closes_at, note, position) VALUES
 ('quantum-lab-tour-1','lab','quantum-lab-tour','量子實驗室參訪 1','2026-12-13T14:00:00+08:00','2026-12-13T14:20:00+08:00','QC-Fab & QC-Test',20,'2026-12-13T08:30:00+08:00','2026-12-13T14:00:00+08:00','',1),
 ('quantum-lab-tour-2','lab','quantum-lab-tour','量子實驗室參訪 2','2026-12-13T14:30:00+08:00','2026-12-13T14:50:00+08:00','QC-Fab & QC-Test',20,'2026-12-13T08:30:00+08:00','2026-12-13T14:30:00+08:00','',2),
 ('quantum-lab-tour-3','lab','quantum-lab-tour','量子實驗室參訪 3','2026-12-13T15:00:00+08:00','2026-12-13T15:20:00+08:00','QC-Fab & QC-Test',20,'2026-12-13T08:30:00+08:00','2026-12-13T15:00:00+08:00','',3),
 ('quantum-lab-tour-4','lab','quantum-lab-tour','量子實驗室參訪 4','2026-12-13T15:30:00+08:00','2026-12-13T15:50:00+08:00','QC-Fab & QC-Test',20,'2026-12-13T08:30:00+08:00','2026-12-13T15:30:00+08:00','',4),
 ('nvidia-workshop','workshop','nvidia-workshop','NVIDIA 量子電腦工作坊',NULL,NULL,'',30,'2026-12-01T00:00:00+08:00','2026-12-13T08:30:00+08:00','詳細時間、地點與名額待主辦單位公布。',10)
ON CONFLICT (id) DO NOTHING;
