-- 2026-12-02: live on-stage lottery. Tickets = floor(QXP/150) + level bonus (Q 1, S 3, SS 5, SSS 7).
-- Each prior win scales a person's weight: 1 win 75%, 2 wins 50%, 3+ wins 25%. Forfeits (not present) do not
-- count as wins. Every draw keeps the winner's weight and the total so the result can be explained afterwards.
CREATE TABLE lottery_prizes (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    position INTEGER NOT NULL DEFAULT 0,
    image BYTEA,
    image_type TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE lottery_draws (
    id BIGSERIAL PRIMARY KEY,
    prize_id BIGINT NOT NULL REFERENCES lottery_prizes(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id),
    status TEXT NOT NULL DEFAULT 'won' CHECK (status IN ('won', 'forfeit')),
    weight NUMERIC NOT NULL,
    total_weight NUMERIC NOT NULL,
    entrants INTEGER NOT NULL,
    actor_id TEXT,
    drawn_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_lottery_draws_prize ON lottery_draws(prize_id, drawn_at);
