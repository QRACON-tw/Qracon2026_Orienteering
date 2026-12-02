CREATE TABLE stations (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    place TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    display_state TEXT NOT NULL DEFAULT 'start' CHECK (display_state IN ('start', 'end'))
);

CREATE TABLE station_checkins (
    user_id TEXT NOT NULL REFERENCES users(id),
    station_id TEXT NOT NULL REFERENCES stations(id),
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, station_id)
);
CREATE INDEX idx_station_checkins_station ON station_checkins(station_id);

INSERT INTO scoring_rules (id, label, points, category)
VALUES ('station_checkin', '議程簽到', 5, 'web');

-- Main talks from src/data/agenda.json, on the QRACON event date in Taipei.
INSERT INTO stations (id, name, place, starts_at, ends_at) VALUES
    ('keynote-dialogue', '開場嘉賓對談：量子計算如何影響我們的未來', '國際會議廳', '2026-12-13T09:30:00+08:00', '2026-12-13T10:00:00+08:00'),
    ('quantum-annealing', '邁向實用量子最佳化：從生活問題認識量子退火', '國際會議廳', '2026-12-13T10:10:00+08:00', '2026-12-13T10:40:00+08:00'),
    ('quantum-basics', '走進量子計算的世界', '關鍵中心演講廳', '2026-12-13T11:00:00+08:00', '2026-12-13T11:30:00+08:00'),
    ('talk-ke-zhong-ting', '超導量子電腦的進展與未來展望：揭開低溫腔體裡的晶片物理', '國際會議廳', '2026-12-13T11:00:00+08:00', '2026-12-13T11:30:00+08:00'),
    ('high-speed-computing', '邁向高效能量子運算的挑戰與未來展望', '國際會議廳', '2026-12-13T11:45:00+08:00', '2026-12-13T12:15:00+08:00'),
    ('error-correction', '量子錯誤更正', '國際會議廳', '2026-12-13T13:45:00+08:00', '2026-12-13T14:15:00+08:00'),
    ('quantum-games', '從遊戲認識量子：量子計算與通訊的互動學習', '關鍵中心演講廳', '2026-12-13T13:45:00+08:00', '2026-12-13T14:15:00+08:00'),
    ('quantum-journey', '量子之旅：學習量子心路歷程', '關鍵中心演講廳', '2026-12-13T14:30:00+08:00', '2026-12-13T15:00:00+08:00'),
    ('talk-huang-yi-de', 'Amazon Braket & Microsoft Azure Quantum 雲端量子電腦介紹', '國際會議廳', '2026-12-13T14:30:00+08:00', '2026-12-13T15:00:00+08:00'),
    ('quantum-compilers', '量子軟體編譯與電子設計自動化', '國際會議廳', '2026-12-13T15:15:00+08:00', '2026-12-13T15:45:00+08:00'),
    ('quantum-biology', '當量子遇見生命：從大自然的量子把戲，到用量子電腦讀懂大腦', '關鍵中心演講廳', '2026-12-13T15:15:00+08:00', '2026-12-13T15:45:00+08:00'),
    ('industry-and-study', '量子產業 ∕ 升學 現況與未來', '國際會議廳', '2026-12-13T16:00:00+08:00', '2026-12-13T16:30:00+08:00'),
    ('quantum-radar', '量子雷達簡介', '關鍵中心演講廳', '2026-12-13T16:00:00+08:00', '2026-12-13T16:30:00+08:00');
