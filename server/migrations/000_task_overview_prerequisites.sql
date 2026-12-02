-- Minimal identity and physical-task schema required by the current backend
-- slices. This is not the complete application schema from the architecture
-- document; additional features need their own forward-only migrations.

CREATE TABLE users (
    id TEXT PRIMARY KEY,
    ticket_number TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name TEXT NOT NULL,
    avatar_id TEXT NOT NULL,
    school TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    role TEXT NOT NULL DEFAULT 'attendee' CHECK (role IN ('attendee', 'worker', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ
);

CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_users_status ON users(status);

CREATE TABLE scoring_rules (
    id TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    points INTEGER NOT NULL,
    max_per_slot INTEGER,
    max_per_user INTEGER,
    daily_cap INTEGER,
    category TEXT NOT NULL CHECK (category IN ('web', 'physical'))
);

CREATE TABLE physical_tasks (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    icon_key TEXT NOT NULL DEFAULT 'task',
    description TEXT NOT NULL,
    completion_method TEXT NOT NULL DEFAULT '',
    method_is_spoiler BOOLEAN NOT NULL DEFAULT FALSE,
    location_label TEXT NOT NULL,
    location_detail TEXT NOT NULL DEFAULT '',
    map_node_id TEXT,
    difficulty INTEGER NOT NULL CHECK (difficulty IN (1, 2, 3)),
    first_rule_id TEXT NOT NULL REFERENCES scoring_rules(id),
    complete_rule_id TEXT NOT NULL REFERENCES scoring_rules(id),
    max_per_user INTEGER NOT NULL DEFAULT 1 CHECK (max_per_user > 0),
    is_outdoor_gate BOOLEAN NOT NULL DEFAULT TRUE,
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE task_scans (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    task_id TEXT NOT NULL REFERENCES physical_tasks(id),
    stage TEXT NOT NULL CHECK (stage IN ('first', 'complete')),
    points INTEGER NOT NULL,
    worker_id TEXT NOT NULL REFERENCES users(id),
    dedupe_key TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_task_scans_user_task ON task_scans(user_id, task_id);
