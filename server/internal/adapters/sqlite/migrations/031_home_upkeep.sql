-- +goose Up
-- Dates are household dates (YYYY-MM-DD) and costs are in pence.
-- repeat_months is 0 for something that happens once. finished is set when that is done.
CREATE TABLE upkeep_jobs (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    due_date TEXT NOT NULL,
    repeat_months INTEGER NOT NULL DEFAULT 0 CHECK (repeat_months >= 0),
    cost_pence INTEGER NOT NULL DEFAULT 0 CHECK (cost_pence >= 0),
    contact TEXT NOT NULL DEFAULT '',
    finished INTEGER NOT NULL DEFAULT 0
);

-- History stays after its job is deleted. previous_due lets an accidental completion be undone.
CREATE TABLE upkeep_history (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    id TEXT NOT NULL UNIQUE,
    job_id TEXT REFERENCES upkeep_jobs(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    done_on TEXT NOT NULL,
    cost_pence INTEGER NOT NULL DEFAULT 0 CHECK (cost_pence >= 0),
    previous_due TEXT NOT NULL
);

CREATE INDEX idx_upkeep_history_job ON upkeep_history(job_id);

-- +goose Down
DELETE FROM settings WHERE key = 'upkeep_reminders';
DROP TABLE upkeep_history;
DROP TABLE upkeep_jobs;
