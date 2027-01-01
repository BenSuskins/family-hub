-- +goose Up
-- Empty means nobody chose a flower, so the app picks one from the goal ID.
ALTER TABLE goals ADD COLUMN flower TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE goals DROP COLUMN flower;
