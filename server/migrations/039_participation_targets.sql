-- A guest host (e.g. a professor running one game) may be limited to registering participation for certain targets only.
ALTER TABLE users ADD COLUMN IF NOT EXISTS participation_targets text[];
