-- +goose Up
ALTER TABLE users ADD COLUMN onboarded_at TIMESTAMP NULL;
