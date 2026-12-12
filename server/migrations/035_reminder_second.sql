-- Second reminder (10 minutes before start): the first one (1 hour before) stays tracked by reminded_at.
ALTER TABLE signups ADD COLUMN reminded10_at TIMESTAMPTZ;
