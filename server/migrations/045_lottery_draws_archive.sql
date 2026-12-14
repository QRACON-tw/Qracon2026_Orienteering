-- Opening the stage lottery starts a fresh round: earlier draws are moved here (never lost) and cleared from lottery_draws.
CREATE TABLE IF NOT EXISTS lottery_draws_archive (LIKE lottery_draws, archived_at timestamptz NOT NULL DEFAULT clock_timestamp());
