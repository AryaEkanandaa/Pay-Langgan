-- +goose Up
-- Per-user cursor for the sidebar's Aktivitas badge: entries by other members
-- after this time count as new. NOW() backfills existing users, so the history
-- already in the log is not reported as new.
ALTER TABLE users ADD COLUMN activity_last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
-- idx_audit_logs_business_created already indexes (business_id, created_at, id).

-- +goose Down
ALTER TABLE users DROP COLUMN activity_last_seen_at;
