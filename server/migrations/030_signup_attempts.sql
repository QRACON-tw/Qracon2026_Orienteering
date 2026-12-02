-- Sign-up site rate limit kept in the database so it survives restarts and is shared by every API process.
-- Only a SHA-256 of the client IP is stored; rows older than an hour are pruned on use.
CREATE TABLE signup_attempts (
    ip_hash TEXT NOT NULL,
    attempted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_signup_attempts_ip_time ON signup_attempts(ip_hash, attempted_at);
