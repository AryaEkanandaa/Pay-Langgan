-- +goose Up
-- Super Admin console: the platform role may read every business (read-only),
-- change only what belongs to the platform, and record its own activity.

-- A suspended business cannot log in or use the dashboard; public pages that
-- already require status='active' (portal, embed, merchant API) close as well.
ALTER TABLE businesses ADD COLUMN suspended_at TIMESTAMPTZ;
ALTER TABLE businesses ADD COLUMN suspended_reason TEXT;

-- Super Admin actions. audit_logs cannot hold them: it requires a business and
-- its policy only accepts actors of that business.
CREATE TABLE platform_audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    business_id UUID REFERENCES businesses(id) ON DELETE SET NULL,
    action VARCHAR(60) NOT NULL,
    entity_type VARCHAR(60) NOT NULL,
    entity_id VARCHAR(100),
    old_value JSONB NOT NULL DEFAULT '{}'::jsonb,
    new_value JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_platform_audit_logs_created ON platform_audit_logs(created_at DESC, id DESC);
CREATE INDEX idx_platform_audit_logs_business_created ON platform_audit_logs(business_id, created_at DESC, id DESC);

-- Tenants get no policy and no grant here on purpose: this log belongs to the
-- platform, not to any business. The worker may write platform events.
ALTER TABLE platform_audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY worker_scope ON platform_audit_logs TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON platform_audit_logs FOR SELECT TO paylanggan_platform USING (true);
CREATE POLICY platform_write ON platform_audit_logs FOR INSERT TO paylanggan_platform
  WITH CHECK (actor_id IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = actor_id AND u.business_id IS NULL));
GRANT SELECT, INSERT, UPDATE, DELETE ON platform_audit_logs TO paylanggan_worker;
GRANT SELECT, INSERT ON platform_audit_logs TO paylanggan_platform;

-- Read access across businesses. The platform_read policies from migration 51
-- already allow every row; these grants decide which columns.
GRANT SELECT ON businesses, services, products, plans, add_ons, coupons, customers,
 subscriptions, subscription_add_ons, subscription_coupons, invoices, invoice_items,
 payments, audit_logs, business_webhook_logs, merchant_embed_sites,
 platform_subscriptions, platform_invoices, platform_checkout_sessions, platform_autopay_charges
 TO paylanggan_platform;
-- Team members without password hashes.
GRANT SELECT (business_id, name, email, role, created_at, updated_at, deactivated_at) ON users TO paylanggan_platform;
DROP POLICY platform_read ON users;
CREATE POLICY platform_read ON users FOR SELECT TO paylanggan_platform USING (true);
-- Delivery state only: no public tokens or rendered email bodies.
GRANT SELECT (id, business_id, recipient, status, attempts, last_error, created_at, sent_at)
 ON invoice_email_deliveries, checkout_email_deliveries TO paylanggan_platform;
-- Autopay outcomes for the business summary, without payment method links.
GRANT SELECT (id, invoice_id, payment_id, status, failure_code, created_at, updated_at)
 ON autopay_charges TO paylanggan_platform;
-- Checkout state shown in subscription and invoice lists, without the
-- payment link or public token.
GRANT SELECT (id, invoice_id, payment_id, business_id, status, expires_at, created_at, updated_at)
 ON checkout_sessions TO paylanggan_platform;
-- Whether a gateway is configured, never its encrypted credentials.
GRANT SELECT (business_id, provider, environment, configured_at, verified_at)
 ON business_payment_gateways TO paylanggan_platform;

-- Writes limited to what the platform owns.
GRANT UPDATE (status, suspended_at, suspended_reason, updated_at) ON businesses TO paylanggan_platform;
CREATE POLICY platform_write ON businesses FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT UPDATE (status, paid_at) ON platform_invoices TO paylanggan_platform;
CREATE POLICY platform_write ON platform_invoices FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT UPDATE (status, billing_anchor, next_billing_date, paid_through, updated_at) ON platform_subscriptions TO paylanggan_platform;
CREATE POLICY platform_write ON platform_subscriptions FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT UPDATE (status, updated_at) ON platform_checkout_sessions TO paylanggan_platform;
CREATE POLICY platform_write ON platform_checkout_sessions FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT UPDATE (status, failure_code, next_check_at, updated_at) ON platform_autopay_charges TO paylanggan_platform;
CREATE POLICY platform_write ON platform_autopay_charges FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
-- Super Admin accounts only: never a business user.
GRANT INSERT (business_id, name, email, password, role, created_at, updated_at) ON users TO paylanggan_platform;
GRANT UPDATE (deactivated_at, password_version, updated_at) ON users TO paylanggan_platform;
CREATE POLICY platform_insert ON users FOR INSERT TO paylanggan_platform
  WITH CHECK (business_id IS NULL AND role = 'super_admin');
CREATE POLICY platform_update ON users FOR UPDATE TO paylanggan_platform
  USING (business_id IS NULL) WITH CHECK (business_id IS NULL AND role = 'super_admin');

-- +goose Down
DROP POLICY platform_update ON users;
DROP POLICY platform_insert ON users;
REVOKE INSERT, UPDATE ON users FROM paylanggan_platform;
DROP POLICY platform_write ON platform_autopay_charges;
DROP POLICY platform_write ON platform_checkout_sessions;
DROP POLICY platform_write ON platform_subscriptions;
DROP POLICY platform_write ON platform_invoices;
DROP POLICY platform_write ON businesses;
REVOKE UPDATE ON businesses, platform_invoices, platform_subscriptions,
 platform_checkout_sessions, platform_autopay_charges FROM paylanggan_platform;

REVOKE SELECT ON businesses, services, products, plans, add_ons, coupons, customers,
 subscriptions, subscription_add_ons, subscription_coupons, invoices, invoice_items,
 payments, audit_logs, business_webhook_logs, merchant_embed_sites,
 platform_subscriptions, platform_invoices, platform_checkout_sessions, platform_autopay_charges,
 users, invoice_email_deliveries, checkout_email_deliveries, business_payment_gateways,
 autopay_charges, checkout_sessions
 FROM paylanggan_platform;
DROP POLICY platform_read ON users;
CREATE POLICY platform_read ON users FOR SELECT TO paylanggan_platform USING (business_id IS NULL);
-- Restore the grants of migration 52.
GRANT SELECT (id, password_version) ON users TO paylanggan_platform;
GRANT SELECT (id, deleted) ON businesses TO paylanggan_platform;
GRANT SELECT (business_id, status) ON platform_subscriptions TO paylanggan_platform;
GRANT SELECT (amount, status, paid_at) ON platform_invoices TO paylanggan_platform;
GRANT SELECT (status, updated_at) ON platform_autopay_charges TO paylanggan_platform;

DROP TABLE platform_audit_logs;
ALTER TABLE businesses DROP COLUMN suspended_reason;
ALTER TABLE businesses DROP COLUMN suspended_at;
