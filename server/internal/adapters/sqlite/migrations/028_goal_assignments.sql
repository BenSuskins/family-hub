-- +goose Up
ALTER TABLE goal_preferences ADD COLUMN notify_when_assigned INTEGER NOT NULL DEFAULT 1;

-- Notifications waiting to tell someone about a goal another person gave them.
CREATE TABLE goal_assignment_deliveries (
    id TEXT PRIMARY KEY,
    goal_id TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id TEXT NOT NULL REFERENCES notification_devices(id) ON DELETE CASCADE,
    assigned_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'sending', 'accepted', 'retry', 'failed')),
    lease_until INTEGER NOT NULL DEFAULT 0,
    expires_at INTEGER NOT NULL,
    UNIQUE (goal_id, device_id)
);

-- +goose Down
DROP TABLE IF EXISTS goal_assignment_deliveries;
ALTER TABLE goal_preferences DROP COLUMN notify_when_assigned;
