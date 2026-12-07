-- +goose Up
-- Phase 1 foundation: UTC defaults, one queue driver for all email queues,
-- bounce/complaint suppression and reminder opt-out.

-- 1. TIMESTAMP columns hold UTC wall-clock time. Their old DEFAULT now() wrote
-- the session's local time instead. Existing rows are corrected by the runner
-- Backend/.tmp/utc-timestamps-migration (this migration changes no data).
ALTER TABLE add_ons ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE businesses ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE businesses ALTER COLUMN updated_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE coupons ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE customers ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE invoice_items ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE invoices ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE payment_attempts ALTER COLUMN attempted_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE payment_attempts ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE payment_methods ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE payments ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE plans ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE products ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE referral_urls ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE services ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE subscription_add_ons ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE subscription_coupons ALTER COLUMN applied_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE subscription_coupons ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE subscriptions ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE subscriptions ALTER COLUMN start_date SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE users ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE users ALTER COLUMN updated_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE webhook_events ALTER COLUMN created_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');
ALTER TABLE webhook_events ALTER COLUMN received_at SET DEFAULT (NOW() AT TIME ZONE 'UTC');

-- 2. Queue driver (internal/services/delivery). Jobs are claimed oldest
-- first, so the queue indexes follow (created_at, id).
DROP INDEX IF EXISTS idx_invoice_email_queue;
DROP INDEX IF EXISTS idx_password_reset_queue;
DROP INDEX IF EXISTS idx_checkout_email_queue;
DROP INDEX IF EXISTS idx_portal_request_queue;
CREATE INDEX idx_invoice_email_queue ON invoice_email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_password_reset_queue ON password_reset_requests(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_checkout_email_queue ON checkout_email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_portal_request_queue ON customer_portal_requests(created_at, id) WHERE status IN ('queued','sending');

-- An invoice email is cancelled when the invoice was paid or voided before
-- sending; password resets can be previewed in development.
ALTER TABLE invoice_email_deliveries DROP CONSTRAINT invoice_email_deliveries_status_check;
ALTER TABLE invoice_email_deliveries ADD CONSTRAINT invoice_email_deliveries_status_check
    CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled'));
ALTER TABLE password_reset_requests DROP CONSTRAINT password_reset_requests_status_check;
ALTER TABLE password_reset_requests ADD CONSTRAINT password_reset_requests_status_check
    CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled'));

-- Classified failure codes (never server responses or credentials).
ALTER TABLE password_reset_requests ADD COLUMN last_error VARCHAR(60);
ALTER TABLE customer_portal_requests ADD COLUMN last_error VARCHAR(60);

-- Platform checkout sessions are polled on their own schedule (phase 2).
ALTER TABLE platform_checkout_sessions
    ADD COLUMN next_check_at TIMESTAMP NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC');
CREATE INDEX idx_platform_checkout_due ON platform_checkout_sessions(next_check_at, id) WHERE status = 'active';

-- 3. Addresses that must not receive email: permanent bounces and complaints
-- reported by the mail provider, or blocked manually. Platform-wide, because
-- the sending domain's reputation is shared by every business.
CREATE TABLE email_suppressions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(320) NOT NULL UNIQUE CHECK (email = lower(btrim(email)) AND email <> ''),
    reason VARCHAR(20) NOT NULL CHECK (reason IN ('bounce','complaint','manual')),
    source VARCHAR(60) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE email_suppressions ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_suppressions FORCE ROW LEVEL SECURITY;
-- The worker records provider events and checks every send.
CREATE POLICY worker_scope ON email_suppressions TO paylanggan_worker USING (true) WITH CHECK (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON email_suppressions TO paylanggan_worker;
CREATE POLICY platform_scope ON email_suppressions TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT SELECT, INSERT, DELETE ON email_suppressions TO paylanggan_platform;
-- A business sees (and may lift bounces or manual blocks of) only addresses of
-- its own customers; customers is itself limited to the business by RLS.
CREATE POLICY tenant_read ON email_suppressions FOR SELECT TO paylanggan_tenant
    USING (EXISTS (SELECT 1 FROM customers c WHERE lower(btrim(c.email)) = email_suppressions.email));
CREATE POLICY tenant_lift ON email_suppressions FOR DELETE TO paylanggan_tenant
    USING (reason IN ('bounce','manual')
        AND EXISTS (SELECT 1 FROM customers c WHERE lower(btrim(c.email)) = email_suppressions.email));
GRANT SELECT, DELETE ON email_suppressions TO paylanggan_tenant;

-- 4. Customers may stop reminder emails (trial ending, invoice due) with the
-- one-click link in those emails. Invoices and receipts are still sent.
ALTER TABLE customers ADD COLUMN reminder_opt_out_at TIMESTAMPTZ;

-- The unsubscribe link carries a checkout email delivery id; the resolver
-- maps it to the business like the other public tokens.
GRANT SELECT (id) ON checkout_email_deliveries TO paylanggan_resolver;

-- +goose Down
REVOKE SELECT (id) ON checkout_email_deliveries FROM paylanggan_resolver;
ALTER TABLE customers DROP COLUMN reminder_opt_out_at;
DROP TABLE email_suppressions;
DROP INDEX IF EXISTS idx_platform_checkout_due;
ALTER TABLE platform_checkout_sessions DROP COLUMN next_check_at;
ALTER TABLE customer_portal_requests DROP COLUMN last_error;
ALTER TABLE password_reset_requests DROP COLUMN last_error;
UPDATE password_reset_requests SET status='sent' WHERE status='previewed';
ALTER TABLE password_reset_requests DROP CONSTRAINT password_reset_requests_status_check;
ALTER TABLE password_reset_requests ADD CONSTRAINT password_reset_requests_status_check
    CHECK (status IN ('queued','sending','sent','failed','cancelled'));
UPDATE invoice_email_deliveries SET status='failed' WHERE status='cancelled';
ALTER TABLE invoice_email_deliveries DROP CONSTRAINT invoice_email_deliveries_status_check;
ALTER TABLE invoice_email_deliveries ADD CONSTRAINT invoice_email_deliveries_status_check
    CHECK (status IN ('queued','sending','sent','previewed','failed'));
DROP INDEX IF EXISTS idx_invoice_email_queue;
DROP INDEX IF EXISTS idx_password_reset_queue;
DROP INDEX IF EXISTS idx_checkout_email_queue;
DROP INDEX IF EXISTS idx_portal_request_queue;
CREATE INDEX idx_invoice_email_queue ON invoice_email_deliveries(next_attempt_at,id) WHERE status IN ('queued','sending');
CREATE INDEX idx_password_reset_queue ON password_reset_requests(next_attempt_at,id) WHERE status IN ('queued','sending');
CREATE INDEX idx_checkout_email_queue ON checkout_email_deliveries(next_attempt_at,id) WHERE status IN ('queued','sending');
CREATE INDEX idx_portal_request_queue ON customer_portal_requests(next_attempt_at) WHERE status IN ('queued','sending');
ALTER TABLE add_ons ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE businesses ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE businesses ALTER COLUMN updated_at SET DEFAULT NOW();
ALTER TABLE coupons ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE customers ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE invoice_items ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE invoices ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE payment_attempts ALTER COLUMN attempted_at SET DEFAULT NOW();
ALTER TABLE payment_attempts ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE payment_methods ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE payments ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE plans ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE products ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE referral_urls ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE services ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE subscription_add_ons ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE subscription_coupons ALTER COLUMN applied_at SET DEFAULT NOW();
ALTER TABLE subscription_coupons ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE subscriptions ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE subscriptions ALTER COLUMN start_date SET DEFAULT NOW();
ALTER TABLE users ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE users ALTER COLUMN updated_at SET DEFAULT NOW();
ALTER TABLE webhook_events ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE webhook_events ALTER COLUMN received_at SET DEFAULT NOW();
