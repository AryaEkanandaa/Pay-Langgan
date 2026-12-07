-- +goose Up
-- The Aktivitas page lists a business's audit log newest first and filters it
-- by member, action and date range in the business's time zone.
--
-- created_at was TIMESTAMP filled by NOW(), i.e. the database server's local
-- time. Interpreting stored values in the same TimeZone keeps every instant
-- unchanged while making date-range filters time-zone safe.
ALTER TABLE audit_logs
    ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE current_setting('TimeZone'),
    ALTER COLUMN created_at SET DEFAULT NOW();

-- These replace the single-column indexes from migration 22 for this page:
-- every query starts with business_id (also the RLS predicate) and is ordered
-- by created_at, id.
CREATE INDEX IF NOT EXISTS idx_audit_logs_business_created
    ON audit_logs(business_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_business_user_created
    ON audit_logs(business_id, user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_business_action_created
    ON audit_logs(business_id, action, created_at DESC, id DESC);
DROP INDEX IF EXISTS idx_audit_logs_business_id;
DROP INDEX IF EXISTS idx_audit_logs_created_at;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at);
CREATE INDEX IF NOT EXISTS idx_audit_logs_business_id ON audit_logs(business_id);
DROP INDEX IF EXISTS idx_audit_logs_business_action_created;
DROP INDEX IF EXISTS idx_audit_logs_business_user_created;
DROP INDEX IF EXISTS idx_audit_logs_business_created;
ALTER TABLE audit_logs
    ALTER COLUMN created_at TYPE TIMESTAMP USING created_at AT TIME ZONE current_setting('TimeZone'),
    ALTER COLUMN created_at SET DEFAULT NOW();
