-- +goose Up
-- Phase 6.5: two small tables go.
--
-- On a database that already holds data, apply this with
-- Backend/.tmp/small-tables-migration: it runs this section in one
-- transaction with a short lock_timeout, checks that every reminder
-- preference reached businesses, and records this version. This file is also
-- what a new database runs.

-- referral_urls was never used by the application. Refuse to drop it if it
-- holds rows after all.
DO $$
BEGIN
    IF to_regclass('referral_urls') IS NOT NULL AND EXISTS (SELECT 1 FROM referral_urls) THEN
        RAISE EXCEPTION 'referral_urls still holds rows; inspect them before dropping the table';
    END IF;
END $$;
DROP TABLE IF EXISTS referral_urls;

-- Reminder emails on/off (one row per business at most) becomes two columns
-- on businesses. enabled_at is when reminders were last turned on: only
-- trials and invoices created after it get reminders. It is NULL for a
-- business that never changed the setting, as the missing row was before.
ALTER TABLE businesses
    ADD COLUMN email_reminders_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN email_reminders_enabled_at TIMESTAMPTZ,
    ADD CONSTRAINT chk_businesses_email_reminders
        CHECK (NOT email_reminders_enabled OR email_reminders_enabled_at IS NOT NULL);
UPDATE businesses b
   SET email_reminders_enabled = p.enabled, email_reminders_enabled_at = p.enabled_at
  FROM email_reminder_preferences p
 WHERE p.business_id = b.id;
DROP TABLE email_reminder_preferences;

-- The tenant changes the setting of its own business (pattern of migration 65).
GRANT UPDATE (email_reminders_enabled, email_reminders_enabled_at) ON businesses TO paylanggan_tenant;

-- +goose Down
CREATE TABLE email_reminder_preferences (
    business_id UUID PRIMARY KEY REFERENCES businesses(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    enabled_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- A business that ever changed the setting has enabled_at; that was a row.
INSERT INTO email_reminder_preferences (business_id, enabled, enabled_at)
SELECT id, email_reminders_enabled, email_reminders_enabled_at
  FROM businesses WHERE email_reminders_enabled_at IS NOT NULL;
ALTER TABLE email_reminder_preferences ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_reminder_preferences FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON email_reminder_preferences
    USING (business_id = paylanggan_business_scope()) WITH CHECK (business_id = paylanggan_business_scope());
CREATE POLICY worker_scope ON email_reminder_preferences TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON email_reminder_preferences FOR SELECT TO paylanggan_platform USING (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON email_reminder_preferences TO paylanggan_tenant, paylanggan_worker;

REVOKE UPDATE (email_reminders_enabled, email_reminders_enabled_at) ON businesses FROM paylanggan_tenant;
ALTER TABLE businesses
    DROP CONSTRAINT chk_businesses_email_reminders,
    DROP COLUMN email_reminders_enabled_at,
    DROP COLUMN email_reminders_enabled;

-- referral_urls as it stood after migrations 51, 54, 61 and 75 (empty).
CREATE TABLE referral_urls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    code VARCHAR(100) NOT NULL UNIQUE,
    target_url TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')
);
CREATE INDEX idx_referral_urls_code ON referral_urls(code);
CREATE INDEX idx_referral_urls_business ON referral_urls(business_id);
ALTER TABLE referral_urls ENABLE ROW LEVEL SECURITY;
ALTER TABLE referral_urls FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON referral_urls
    USING (business_id = paylanggan_business_scope()) WITH CHECK (business_id = paylanggan_business_scope());
CREATE POLICY worker_scope ON referral_urls TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON referral_urls FOR SELECT TO paylanggan_platform USING (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON referral_urls TO paylanggan_tenant, paylanggan_worker;
