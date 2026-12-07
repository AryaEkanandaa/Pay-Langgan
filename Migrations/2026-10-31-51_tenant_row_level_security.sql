-- +goose Up
-- Webhook inbox rows need an owner before they can be isolated by RLS. Events
-- that cannot be matched to a checkout stay unowned and invisible to tenants.
ALTER TABLE webhook_events ADD COLUMN business_id VARCHAR(50) REFERENCES businesses(id);
UPDATE webhook_events AS w SET business_id = c.business_id
FROM checkout_sessions AS cs
JOIN invoices AS i ON i.id = cs.invoice_id
JOIN subscriptions AS s ON s.id = i.subscription_id
JOIN customers AS c ON c.id = s.customer_id
WHERE w.provider = cs.provider
  AND (w.reference_id = cs.reference_id OR w.reference_id = cs.provider_session_id)
  AND w.business_id IS NULL;
CREATE INDEX idx_webhook_events_business ON webhook_events(business_id, id);

-- These public checkout tables need a directly searchable owner. Existing
-- repository INSERT statements keep working through the ownership triggers.
ALTER TABLE checkout_sessions ADD COLUMN business_id VARCHAR(50) REFERENCES businesses(id);
UPDATE checkout_sessions cs SET business_id=c.business_id
FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id
JOIN customers c ON c.id=s.customer_id WHERE cs.invoice_id=i.id;
ALTER TABLE checkout_sessions ALTER COLUMN business_id SET NOT NULL;
CREATE INDEX idx_checkout_sessions_business ON checkout_sessions(business_id,id);

ALTER TABLE trial_card_sessions ADD COLUMN business_id VARCHAR(50) REFERENCES businesses(id);
UPDATE trial_card_sessions tc SET business_id=c.business_id
FROM subscriptions s JOIN customers c ON c.id=s.customer_id
WHERE tc.subscription_id=s.id;
ALTER TABLE trial_card_sessions ALTER COLUMN business_id SET NOT NULL;
CREATE INDEX idx_trial_card_sessions_business ON trial_card_sessions(business_id,id);

CREATE FUNCTION paylanggan_checkout_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id text;
BEGIN
  SELECT c.business_id INTO owner_id FROM invoices i
  JOIN subscriptions s ON s.id=i.subscription_id
  JOIN customers c ON c.id=s.customer_id WHERE i.id=NEW.invoice_id;
  IF owner_id IS NULL OR (NEW.business_id IS NOT NULL AND NEW.business_id<>owner_id) THEN
    RAISE EXCEPTION 'checkout business does not match invoice';
  END IF;
  NEW.business_id := owner_id;
  RETURN NEW;
END $$;
CREATE TRIGGER checkout_owner BEFORE INSERT OR UPDATE OF invoice_id,business_id
ON checkout_sessions FOR EACH ROW EXECUTE FUNCTION paylanggan_checkout_owner();

CREATE FUNCTION paylanggan_trial_card_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id text;
BEGIN
  SELECT c.business_id INTO owner_id FROM subscriptions s
  JOIN customers c ON c.id=s.customer_id WHERE s.id=NEW.subscription_id;
  IF owner_id IS NULL OR (NEW.business_id IS NOT NULL AND NEW.business_id<>owner_id) THEN
    RAISE EXCEPTION 'trial card business does not match subscription';
  END IF;
  NEW.business_id := owner_id;
  RETURN NEW;
END $$;
CREATE TRIGGER trial_card_owner BEFORE INSERT OR UPDATE OF subscription_id,business_id
ON trial_card_sessions FOR EACH ROW EXECUTE FUNCTION paylanggan_trial_card_owner();

-- Explicit checks matter: PostgreSQL foreign-key validation itself bypasses
-- RLS, so a single foreign key cannot prevent a cross-business relationship.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id
    JOIN plans p ON p.id=s.plan_id JOIN products pr ON pr.id=p.product_id
    JOIN services sv ON sv.id=pr.service_id WHERE c.business_id<>sv.business_id
  ) OR EXISTS (
    SELECT 1 FROM subscription_add_ons sa JOIN subscriptions s ON s.id=sa.subscription_id
    JOIN customers c ON c.id=s.customer_id JOIN add_ons a ON a.id=sa.add_on_id
    JOIN products pr ON pr.id=a.product_id JOIN services sv ON sv.id=pr.service_id
    WHERE c.business_id<>sv.business_id
  ) OR EXISTS (
    SELECT 1 FROM subscription_coupons sc JOIN subscriptions s ON s.id=sc.subscription_id
    JOIN customers c ON c.id=s.customer_id JOIN coupons cp ON cp.id=sc.coupon_id
    WHERE c.business_id<>cp.business_id
  ) OR EXISTS (
    SELECT 1 FROM merchant_orders mo JOIN plans p ON p.id=mo.plan_id
    JOIN products pr ON pr.id=p.product_id JOIN services sv ON sv.id=pr.service_id
    WHERE mo.business_id<>sv.business_id
  ) OR EXISTS (
    SELECT 1 FROM merchant_embed_site_plans sp JOIN merchant_embed_sites site ON site.id=sp.site_id
    JOIN plans p ON p.id=sp.plan_id JOIN products pr ON pr.id=p.product_id
    JOIN services sv ON sv.id=pr.service_id WHERE site.business_id<>sv.business_id
  ) THEN
    RAISE EXCEPTION 'Cross-business references exist; correct them before enabling RLS';
  END IF;
END $$;

-- The application sets this only after authenticating a user or public token.
-- Missing or empty scope matches no business. IDs are VARCHAR, not UUID.
CREATE FUNCTION paylanggan_business_scope() RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.business_id', true), '')
$$;

-- Login credentials are provisioned separately. NOLOGIN roles keep database
-- privileges separate from the password used by each process.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='paylanggan_tenant') THEN
    CREATE ROLE paylanggan_tenant NOLOGIN NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='paylanggan_identity') THEN
    CREATE ROLE paylanggan_identity NOLOGIN NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='paylanggan_resolver') THEN
    CREATE ROLE paylanggan_resolver NOLOGIN NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='paylanggan_worker') THEN
    CREATE ROLE paylanggan_worker NOLOGIN NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='paylanggan_platform') THEN
    CREATE ROLE paylanggan_platform NOLOGIN NOBYPASSRLS;
  END IF;
END $$;

DO $$
BEGIN
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO paylanggan_tenant,paylanggan_identity,paylanggan_resolver,paylanggan_worker,paylanggan_platform', current_schema());
  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA %I TO paylanggan_tenant,paylanggan_worker', current_schema());
  EXECUTE format('GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA %I TO paylanggan_tenant,paylanggan_worker,paylanggan_identity', current_schema());
  EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO paylanggan_platform', current_schema());
END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON businesses,users,password_reset_requests TO paylanggan_identity;
GRANT SELECT ON businesses,checkout_sessions,trial_card_sessions,merchant_api_keys,
 merchant_embed_sites,business_payment_gateways,invoice_email_deliveries,
 checkout_email_deliveries,portal_checkout_access TO paylanggan_resolver;

-- Every tenant-owned table gets a policy for reads and writes. For tables with
-- multiple foreign keys, the expression checks every owner, not merely one.
DO $policies$
DECLARE
  entry record;
BEGIN
  FOR entry IN
    SELECT * FROM (VALUES
      ('businesses', 'id = paylanggan_business_scope()'),
      ('users', 'business_id = paylanggan_business_scope()'),
      ('services', 'business_id = paylanggan_business_scope()'),
      ('products', 'EXISTS (SELECT 1 FROM services sv WHERE sv.id = service_id AND sv.business_id = paylanggan_business_scope())'),
      ('plans', 'EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id = pr.service_id WHERE pr.id = product_id AND sv.business_id = paylanggan_business_scope())'),
      ('add_ons', 'EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id = pr.service_id WHERE pr.id = product_id AND sv.business_id = paylanggan_business_scope())'),
      ('coupons', 'business_id = paylanggan_business_scope()'),
      ('customers', 'business_id = paylanggan_business_scope()'),
      ('subscriptions', 'EXISTS (SELECT 1 FROM customers c WHERE c.id = customer_id AND c.business_id = paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM plans p JOIN products pr ON pr.id=p.product_id JOIN services sv ON sv.id=pr.service_id WHERE p.id=plan_id AND sv.business_id=paylanggan_business_scope())'),
      ('subscription_add_ons', 'EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM add_ons a JOIN products pr ON pr.id=a.product_id JOIN services sv ON sv.id=pr.service_id WHERE a.id=add_on_id AND sv.business_id=paylanggan_business_scope())'),
      ('payment_methods', 'EXISTS (SELECT 1 FROM customers c WHERE c.id=customer_id AND c.business_id=paylanggan_business_scope())'),
      ('invoices', 'EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope())'),
      ('payments', 'EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=invoice_id AND c.business_id=paylanggan_business_scope())'),
      ('billing_queue', 'EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope())'),
      ('referral_urls', 'business_id = paylanggan_business_scope()'),
      ('invoice_items', 'EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=invoice_id AND c.business_id=paylanggan_business_scope())'),
      ('subscription_coupons', 'EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM coupons cp WHERE cp.id=coupon_id AND cp.business_id=paylanggan_business_scope())'),
      ('payment_attempts', 'EXISTS (SELECT 1 FROM payments p WHERE p.id=payment_attempts.payment_id AND p.invoice_id=payment_attempts.invoice_id) AND EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=payment_attempts.invoice_id AND c.business_id=paylanggan_business_scope())'),
      ('webhook_events', 'business_id = paylanggan_business_scope()'),
      ('audit_logs', 'business_id = paylanggan_business_scope() AND (user_id IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id=user_id AND u.business_id=paylanggan_business_scope()))'),
      ('checkout_sessions', 'business_id=paylanggan_business_scope() AND EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=checkout_sessions.invoice_id AND c.business_id=paylanggan_business_scope()) AND (payment_id IS NULL OR EXISTS (SELECT 1 FROM payments p WHERE p.id=checkout_sessions.payment_id AND p.invoice_id=checkout_sessions.invoice_id))'),
      ('subscription_autopay', 'EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM payment_methods pm JOIN customers c ON c.id=pm.customer_id JOIN subscriptions s ON s.customer_id=c.id WHERE pm.id=payment_method_id AND s.id=subscription_id) AND (updated_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id=updated_by AND u.business_id=paylanggan_business_scope()))'),
      ('autopay_charges', 'EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=autopay_charges.invoice_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM payments p WHERE p.id=autopay_charges.payment_id AND p.invoice_id=autopay_charges.invoice_id) AND EXISTS (SELECT 1 FROM payment_methods pm JOIN subscriptions s ON s.customer_id=pm.customer_id JOIN invoices i ON i.subscription_id=s.id WHERE pm.id=autopay_charges.payment_method_id AND i.id=autopay_charges.invoice_id)'),
      ('platform_subscriptions', 'business_id = paylanggan_business_scope()'),
      ('platform_invoices', 'business_id = paylanggan_business_scope()'),
      ('platform_checkout_sessions', 'EXISTS (SELECT 1 FROM platform_invoices i WHERE i.id=invoice_id AND i.business_id=paylanggan_business_scope())'),
      ('platform_autopay_charges', 'EXISTS (SELECT 1 FROM platform_invoices i WHERE i.id=invoice_id AND i.business_id=paylanggan_business_scope())'),
      ('merchant_api_keys', 'business_id = paylanggan_business_scope()'),
      ('merchant_orders', 'business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM plans p JOIN products pr ON pr.id=p.product_id JOIN services sv ON sv.id=pr.service_id WHERE p.id=plan_id AND sv.business_id=paylanggan_business_scope()) AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=invoice_id AND c.business_id=paylanggan_business_scope()))'),
      ('merchant_embed_sites', 'business_id = paylanggan_business_scope()'),
      ('merchant_embed_site_plans', 'EXISTS (SELECT 1 FROM merchant_embed_sites site WHERE site.id=site_id AND site.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM plans p JOIN products pr ON pr.id=p.product_id JOIN services sv ON sv.id=pr.service_id WHERE p.id=plan_id AND sv.business_id=paylanggan_business_scope())'),
      ('business_payment_gateways', 'business_id = paylanggan_business_scope()'),
      ('business_webhook_logs', 'business_id = paylanggan_business_scope()'),
      ('invoice_email_deliveries', 'business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE i.id=invoice_id AND c.business_id=paylanggan_business_scope())'),
      ('checkout_email_deliveries', 'business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=checkout_email_deliveries.subscription_id AND c.business_id=paylanggan_business_scope()) AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i WHERE i.id=checkout_email_deliveries.invoice_id AND i.subscription_id=checkout_email_deliveries.subscription_id))'),
      ('email_reminder_preferences', 'business_id = paylanggan_business_scope()'),
      ('customer_portal_requests', 'EXISTS (SELECT 1 FROM merchant_embed_sites site WHERE site.id=site_id AND site.business_id=paylanggan_business_scope())'),
      ('customer_portal_sessions', 'EXISTS (SELECT 1 FROM merchant_embed_sites site WHERE site.id=site_id AND site.business_id=paylanggan_business_scope())'),
      ('portal_checkout_access', 'EXISTS (SELECT 1 FROM checkout_sessions cs JOIN invoices i ON i.id=cs.invoice_id JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id WHERE cs.id=checkout_id AND c.business_id=paylanggan_business_scope())'),
      ('trial_card_sessions', 'business_id=paylanggan_business_scope() AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope())'),
      ('password_reset_requests', 'EXISTS (SELECT 1 FROM users u WHERE u.id=user_id AND u.business_id=paylanggan_business_scope())')
    ) AS t(table_name, predicate)
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', entry.table_name);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', entry.table_name);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (%s) WITH CHECK (%s)', entry.table_name, entry.predicate, entry.predicate);
  END LOOP;
END $policies$;

-- Login and reset lookup are intentionally cross-business and cannot run as
-- a tenant. Resolver can only read opaque-token lookup records, never mutate.
CREATE POLICY identity_scope ON businesses TO paylanggan_identity USING (true) WITH CHECK (true);
CREATE POLICY identity_scope ON users TO paylanggan_identity USING (true) WITH CHECK (true);
CREATE POLICY identity_scope ON password_reset_requests TO paylanggan_identity USING (true) WITH CHECK (true);
DO $roles$
DECLARE entry record;
BEGIN
  FOR entry IN SELECT unnest(ARRAY[
    'businesses','checkout_sessions','trial_card_sessions','merchant_api_keys',
    'merchant_embed_sites','business_payment_gateways','invoice_email_deliveries',
    'checkout_email_deliveries','portal_checkout_access']) AS table_name
  LOOP
    EXECUTE format('CREATE POLICY resolver_lookup ON %I FOR SELECT TO paylanggan_resolver USING (true)',entry.table_name);
  END LOOP;
  FOR entry IN SELECT tablename FROM pg_policies
    WHERE schemaname=current_schema() AND policyname='tenant_isolation'
  LOOP
    EXECUTE format('CREATE POLICY worker_scope ON %I TO paylanggan_worker USING (true) WITH CHECK (true)',entry.tablename);
    EXECUTE format('CREATE POLICY platform_read ON %I FOR SELECT TO paylanggan_platform USING (true)',entry.tablename);
  END LOOP;
END $roles$;

-- checkout_rate_limits contains one-way bucket hashes, not business records.

-- +goose Down
DO $policies$
DECLARE entry record;
BEGIN
  FOR entry IN SELECT schemaname,tablename,policyname FROM pg_policies
    WHERE schemaname=current_schema() AND policyname IN ('identity_scope','resolver_lookup','worker_scope','platform_read')
  LOOP
    EXECUTE format('DROP POLICY %I ON %I.%I',entry.policyname,entry.schemaname,entry.tablename);
  END LOOP;
  FOR entry IN SELECT schemaname, tablename FROM pg_policies
    WHERE schemaname=current_schema() AND policyname='tenant_isolation'
  LOOP
    EXECUTE format('DROP POLICY tenant_isolation ON %I.%I', entry.schemaname, entry.tablename);
    EXECUTE format('ALTER TABLE %I.%I NO FORCE ROW LEVEL SECURITY', entry.schemaname, entry.tablename);
    EXECUTE format('ALTER TABLE %I.%I DISABLE ROW LEVEL SECURITY', entry.schemaname, entry.tablename);
  END LOOP;
END $policies$;
DROP FUNCTION paylanggan_business_scope();
DROP TRIGGER trial_card_owner ON trial_card_sessions;
DROP FUNCTION paylanggan_trial_card_owner();
DROP TRIGGER checkout_owner ON checkout_sessions;
DROP FUNCTION paylanggan_checkout_owner();
DROP INDEX idx_trial_card_sessions_business;
ALTER TABLE trial_card_sessions DROP COLUMN business_id;
DROP INDEX idx_checkout_sessions_business;
ALTER TABLE checkout_sessions DROP COLUMN business_id;
DROP INDEX idx_webhook_events_business;
ALTER TABLE webhook_events DROP COLUMN business_id;
