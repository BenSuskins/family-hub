-- +goose Up
ALTER TABLE ical_subscriptions ADD COLUMN color TEXT NOT NULL DEFAULT 'indigo';
