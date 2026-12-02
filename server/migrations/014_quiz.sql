-- Per-station quiz (docs/12 §4). One question set per station; a set is
-- live once it has questions. Each attendee answers once.
CREATE TABLE quiz_questions (
    station_id TEXT NOT NULL REFERENCES stations(id),
    position INTEGER NOT NULL CHECK (position BETWEEN 1 AND 20),
    prompt TEXT NOT NULL,
    options JSONB NOT NULL CHECK (jsonb_typeof(options) = 'array' AND jsonb_array_length(options) BETWEEN 2 AND 4),
    correct_index INTEGER NOT NULL CHECK (correct_index >= 0 AND correct_index < 4),
    explanation TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (station_id, position)
);

CREATE TABLE quiz_attempts (
    user_id TEXT NOT NULL REFERENCES users(id),
    station_id TEXT NOT NULL REFERENCES stations(id),
    submitted_at TIMESTAMPTZ NOT NULL,
    correct_count INTEGER NOT NULL,
    PRIMARY KEY (user_id, station_id)
);
CREATE INDEX idx_quiz_attempts_station ON quiz_attempts(station_id);

CREATE TABLE quiz_answers (
    user_id TEXT NOT NULL,
    station_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    selected_index INTEGER NOT NULL,
    is_correct BOOLEAN NOT NULL,
    explanation_viewed_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, station_id, position),
    FOREIGN KEY (user_id, station_id) REFERENCES quiz_attempts(user_id, station_id)
);

INSERT INTO scoring_rules (id, label, points, category)
VALUES ('quiz_answer', '問答遊戲', 2, 'web')
ON CONFLICT (id) DO NOTHING;
