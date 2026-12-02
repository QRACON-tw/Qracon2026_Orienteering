-- Winners confirm at the stage: staff tap the winner's lanyard (登錄參與 → 領獎).
ALTER TABLE lottery_draws ADD COLUMN claimed_at TIMESTAMPTZ;
ALTER TABLE lottery_draws ADD COLUMN claimed_by TEXT;
