-- Staff-recorded participation (lecture questions, games, lunch). Each row is one registration; the score
-- for repeatable actions depends on how many came before (see checkins/participation.go).
CREATE TABLE participation_logs (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    target TEXT NOT NULL,
    action TEXT NOT NULL,
    points INTEGER NOT NULL CHECK (points >= 0),
    actor_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_participation_user_target ON participation_logs(user_id, target, action);
CREATE UNIQUE INDEX uniq_participation_lunch ON participation_logs(user_id) WHERE target = 'lunch';

INSERT INTO scoring_rules (id, label, points, category) VALUES
    ('lecture_question', '講座提問', 15, 'physical'),
    ('game_tic_tac_toe', '量子圈圈叉叉', 15, 'physical'),
    ('game_logic_gates', '量子邏輯閘', 25, 'physical'),
    ('game_playground', 'Quantum Cat''s Playground', 20, 'physical')
ON CONFLICT (id) DO NOTHING;
