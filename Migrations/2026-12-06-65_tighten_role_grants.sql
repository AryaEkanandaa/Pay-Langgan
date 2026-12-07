-- +goose Up
-- Phase 3.3: each application role keeps only the privileges its code uses.
-- Migration 51 granted full DML on every table to the tenant and worker
-- roles; this narrows it. Requires the API change that runs a business's own
-- PayLanggan subscription (platform billing) on the worker pool.

-- Tenant: PayLanggan's subscription tables are read-only for a business.
-- Status and invoices are shown on the dashboard; payments, renewals and
-- cancellations are written by the worker pool and the platform console.
REVOKE INSERT, UPDATE, DELETE ON platform_subscriptions, platform_invoices,
 platform_checkout_sessions, platform_autopay_charges FROM paylanggan_tenant;

-- Tenant: the activity log is append-only.
REVOKE UPDATE, DELETE ON audit_logs FROM paylanggan_tenant;

-- Tenant: a business changes only its own name and settings
-- (UpdateMyBusiness, logo upload). Status, suspension and deletion belong to
-- the platform; businesses are created at sign-up by the identity role.
REVOKE INSERT, UPDATE, DELETE ON businesses FROM paylanggan_tenant;
GRANT UPDATE (name, meta, updated_at) ON businesses TO paylanggan_tenant;

-- Worker: audit logs are append-only for it too.
REVOKE UPDATE, DELETE ON platform_audit_logs FROM paylanggan_worker;
REVOKE DELETE ON audit_logs FROM paylanggan_worker;

-- Platform console: only the columns its screens show, so a column added to
-- these tables later is not exposed to the console by default.
REVOKE SELECT ON customers, audit_logs FROM paylanggan_platform;
GRANT SELECT (id, business_id, name, email, contact, meta, created_at) ON customers TO paylanggan_platform;
GRANT SELECT (id, business_id, user_id, action, entity_type, entity_id, old_value, new_value, created_at)
 ON audit_logs TO paylanggan_platform;

-- Rate limit buckets (SHA-256 hashes and counters): explicit grants and a
-- policy per role instead of the blanket grant from migration 51. Only the
-- worker's maintenance job deletes old buckets.
REVOKE DELETE ON checkout_rate_limits FROM paylanggan_tenant;
ALTER TABLE checkout_rate_limits ENABLE ROW LEVEL SECURITY;
CREATE POLICY rate_limit_buckets ON checkout_rate_limits
 TO paylanggan_tenant, paylanggan_identity, paylanggan_worker USING (true) WITH CHECK (true);

-- goose's version table belongs to the migration login only.
DO $goose$
BEGIN
  IF to_regclass('goose_db_version') IS NOT NULL THEN
    REVOKE ALL ON goose_db_version FROM paylanggan_tenant, paylanggan_identity,
     paylanggan_resolver, paylanggan_worker, paylanggan_platform;
  END IF;
END $goose$;

-- +goose Down
DROP POLICY rate_limit_buckets ON checkout_rate_limits;
ALTER TABLE checkout_rate_limits DISABLE ROW LEVEL SECURITY;
GRANT DELETE ON checkout_rate_limits TO paylanggan_tenant;
REVOKE SELECT (id, business_id, user_id, action, entity_type, entity_id, old_value, new_value, created_at)
 ON audit_logs FROM paylanggan_platform;
REVOKE SELECT (id, business_id, name, email, contact, meta, created_at) ON customers FROM paylanggan_platform;
GRANT SELECT ON customers, audit_logs TO paylanggan_platform;
GRANT DELETE ON audit_logs TO paylanggan_worker;
GRANT UPDATE, DELETE ON platform_audit_logs TO paylanggan_worker;
REVOKE UPDATE (name, meta, updated_at) ON businesses FROM paylanggan_tenant;
GRANT INSERT, UPDATE, DELETE ON businesses TO paylanggan_tenant;
GRANT UPDATE, DELETE ON audit_logs TO paylanggan_tenant;
GRANT INSERT, UPDATE, DELETE ON platform_subscriptions, platform_invoices,
 platform_checkout_sessions, platform_autopay_charges TO paylanggan_tenant;
