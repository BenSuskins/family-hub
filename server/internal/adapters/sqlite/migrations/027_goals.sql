-- +goose Up
CREATE TABLE goals (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    period TEXT NOT NULL CHECK (period IN ('weekly', 'monthly', 'annual')),
    measure TEXT NOT NULL CHECK (measure IN ('count', 'done', 'milestones', 'value')),
    repeating INTEGER NOT NULL DEFAULT 0,
    target REAL NOT NULL,
    start_value REAL NOT NULL DEFAULT 0,
    unit TEXT NOT NULL DEFAULT '',
    paused INTEGER NOT NULL DEFAULT 0,
    archived INTEGER NOT NULL DEFAULT 0,
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE goal_assignees (
    goal_id TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (goal_id, user_id)
);

CREATE TABLE goal_milestones (
    id TEXT PRIMARY KEY,
    goal_id TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    position INTEGER NOT NULL
);
CREATE INDEX idx_goal_milestones_goal ON goal_milestones(goal_id);

-- Dates are household calendar days. end_date is the first day after the period.
CREATE TABLE goal_periods (
    id TEXT PRIMARY KEY,
    goal_id TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    target REAL NOT NULL,
    start_value REAL NOT NULL DEFAULT 0,
    progress REAL NOT NULL DEFAULT 0,
    state TEXT NOT NULL CHECK (state IN ('active', 'completed', 'missed', 'paused')),
    completed_at INTEGER,
    UNIQUE (goal_id, start_date)
);

CREATE TABLE goal_entries (
    id TEXT PRIMARY KEY,
    period_id TEXT NOT NULL REFERENCES goal_periods(id) ON DELETE CASCADE,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    amount REAL NOT NULL,
    milestone_id TEXT REFERENCES goal_milestones(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_goal_entries_period ON goal_entries(period_id);
CREATE UNIQUE INDEX idx_goal_entries_milestone ON goal_entries(period_id, milestone_id)
    WHERE milestone_id IS NOT NULL;

-- weekday follows Apple's Calendar numbering: 1 is Sunday.
CREATE TABLE goal_preferences (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    check_in_enabled INTEGER NOT NULL,
    check_in_weekday INTEGER NOT NULL CHECK (check_in_weekday BETWEEN 1 AND 7),
    check_in_time TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS goal_preferences;
DROP TABLE IF EXISTS goal_entries;
DROP TABLE IF EXISTS goal_periods;
DROP TABLE IF EXISTS goal_milestones;
DROP TABLE IF EXISTS goal_assignees;
DROP TABLE IF EXISTS goals;
