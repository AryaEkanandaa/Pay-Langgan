-- +goose Up
-- +goose StatementBegin
DO $migration$
DECLARE
    app_schema text := current_schema();
    tables_to_convert text[];
    table_list text;
    has_rows boolean;
    saved_foreign_keys jsonb;
    saved_policies jsonb;
    old_sequences text[];
    relation_name text;
    sequence_name text;
    roles_sql text;
    entry record;
BEGIN
    CREATE TEMP TABLE paylanggan_uuid_columns (table_name text, column_name text, generated_id boolean) ON COMMIT DROP;
    INSERT INTO paylanggan_uuid_columns VALUES
        ('add_ons', 'id', true),
        ('add_ons', 'product_id', false),
        ('audit_logs', 'business_id', false),
        ('audit_logs', 'id', true),
        ('audit_logs', 'user_id', false),
        ('autopay_charges', 'id', true),
        ('autopay_charges', 'invoice_id', false),
        ('autopay_charges', 'payment_id', false),
        ('autopay_charges', 'payment_method_id', false),
        ('billing_queue', 'id', true),
        ('billing_queue', 'subscription_id', false),
        ('business_payment_gateways', 'business_id', false),
        ('business_webhook_logs', 'business_id', false),
        ('business_webhook_logs', 'id', true),
        ('businesses', 'id', true),
        ('checkout_email_deliveries', 'business_id', false),
        ('checkout_email_deliveries', 'id', true),
        ('checkout_email_deliveries', 'invoice_id', false),
        ('checkout_email_deliveries', 'subscription_id', false),
        ('checkout_sessions', 'business_id', false),
        ('checkout_sessions', 'id', true),
        ('checkout_sessions', 'invoice_id', false),
        ('checkout_sessions', 'payment_id', false),
        ('coupons', 'business_id', false),
        ('coupons', 'id', true),
        ('customer_portal_requests', 'id', true),
        ('customer_portal_requests', 'site_id', false),
        ('customer_portal_sessions', 'id', true),
        ('customer_portal_sessions', 'site_id', false),
        ('customers', 'business_id', false),
        ('customers', 'id', true),
        ('email_reminder_preferences', 'business_id', false),
        ('invoice_email_deliveries', 'business_id', false),
        ('invoice_email_deliveries', 'id', true),
        ('invoice_email_deliveries', 'invoice_id', false),
        ('invoice_items', 'id', true),
        ('invoice_items', 'invoice_id', false),
        ('invoices', 'id', true),
        ('invoices', 'subscription_id', false),
        ('merchant_api_keys', 'business_id', false),
        ('merchant_api_keys', 'id', true),
        ('merchant_embed_site_plans', 'plan_id', false),
        ('merchant_embed_site_plans', 'site_id', false),
        ('merchant_embed_sites', 'business_id', false),
        ('merchant_embed_sites', 'id', true),
        ('merchant_orders', 'business_id', false),
        ('merchant_orders', 'id', true),
        ('merchant_orders', 'invoice_id', false),
        ('merchant_orders', 'plan_id', false),
        ('merchant_orders', 'subscription_id', false),
        ('password_reset_requests', 'id', true),
        ('password_reset_requests', 'user_id', false),
        ('payment_attempts', 'id', true),
        ('payment_attempts', 'invoice_id', false),
        ('payment_attempts', 'payment_id', false),
        ('payment_methods', 'customer_id', false),
        ('payment_methods', 'id', true),
        ('payments', 'id', true),
        ('payments', 'invoice_id', false),
        ('plans', 'id', true),
        ('plans', 'product_id', false),
        ('platform_autopay_charges', 'id', true),
        ('platform_autopay_charges', 'invoice_id', false),
        ('platform_checkout_sessions', 'id', true),
        ('platform_checkout_sessions', 'invoice_id', false),
        ('platform_invoices', 'business_id', false),
        ('platform_invoices', 'id', true),
        ('platform_subscriptions', 'business_id', false),
        ('portal_checkout_access', 'checkout_id', false),
        ('products', 'id', true),
        ('products', 'service_id', false),
        ('referral_urls', 'business_id', false),
        ('referral_urls', 'id', true),
        ('services', 'business_id', false),
        ('services', 'id', true),
        ('subscription_add_ons', 'add_on_id', false),
        ('subscription_add_ons', 'id', true),
        ('subscription_add_ons', 'subscription_id', false),
        ('subscription_autopay', 'payment_method_id', false),
        ('subscription_autopay', 'subscription_id', false),
        ('subscription_autopay', 'updated_by', false),
        ('subscription_coupons', 'coupon_id', false),
        ('subscription_coupons', 'id', true),
        ('subscription_coupons', 'subscription_id', false),
        ('subscriptions', 'customer_id', false),
        ('subscriptions', 'id', true),
        ('subscriptions', 'plan_id', false),
        ('trial_card_sessions', 'business_id', false),
        ('trial_card_sessions', 'id', true),
        ('trial_card_sessions', 'subscription_id', false),
        ('users', 'business_id', false),
        ('users', 'id', true),
        ('webhook_events', 'business_id', false),
        ('webhook_events', 'id', true);

    SELECT array_agg(DISTINCT table_name ORDER BY table_name),
        string_agg(DISTINCT format('%I.%I', app_schema, table_name), ', ')
    INTO tables_to_convert, table_list FROM paylanggan_uuid_columns;

    -- Fail closed if a migration account cannot see rows because of RLS.
    PERFORM set_config('row_security', 'off', true);

    -- Prevent concurrent inserts between the empty-schema check and conversion.
    EXECUTE 'LOCK TABLE ' || table_list || ' IN ACCESS EXCLUSIVE MODE';
    FOREACH relation_name IN ARRAY tables_to_convert LOOP
        EXECUTE format('SELECT EXISTS (SELECT FROM %I.%I)', app_schema, relation_name) INTO has_rows;
        IF has_rows THEN
            RAISE EXCEPTION 'UUID conversion requires an empty PayLanggan database (table % has data)', relation_name;
        END IF;
    END LOOP;

    SELECT jsonb_agg(jsonb_build_object('table_name', rel.relname, 'name', fk.conname,
        'definition', pg_get_constraintdef(fk.oid)))
    INTO saved_foreign_keys
    FROM pg_constraint fk JOIN pg_class rel ON rel.oid = fk.conrelid
    JOIN pg_namespace ns ON ns.oid = rel.relnamespace
    WHERE fk.contype = 'f' AND ns.nspname = app_schema AND rel.relname = ANY(tables_to_convert);

    SELECT jsonb_agg(to_jsonb(p)) INTO saved_policies FROM pg_policies p
    WHERE schemaname = app_schema AND tablename = ANY(tables_to_convert);

    SELECT array_agg(seq) FILTER (WHERE seq IS NOT NULL) INTO old_sequences
    FROM (SELECT pg_get_serial_sequence(format('%I.%I', app_schema, table_name), column_name) AS seq
          FROM paylanggan_uuid_columns WHERE generated_id) AS sequences;

    FOR entry IN SELECT * FROM jsonb_to_recordset(saved_policies) AS p(tablename text, policyname text) LOOP
        EXECUTE format('DROP POLICY %I ON %I.%I', entry.policyname, app_schema, entry.tablename);
    END LOOP;
    FOR entry IN SELECT * FROM jsonb_to_recordset(saved_foreign_keys) AS f(table_name text, name text) LOOP
        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT %I', app_schema, entry.table_name, entry.name);
    END LOOP;
    DROP TRIGGER checkout_owner ON checkout_sessions;
    DROP TRIGGER trial_card_owner ON trial_card_sessions;

    FOR entry IN SELECT * FROM paylanggan_uuid_columns ORDER BY table_name, column_name LOOP
        EXECUTE format('ALTER TABLE %I.%I ALTER COLUMN %I DROP DEFAULT, ALTER COLUMN %I TYPE uuid USING NULL::uuid',
            app_schema, entry.table_name, entry.column_name, entry.column_name);
        IF entry.generated_id THEN
            EXECUTE format('ALTER TABLE %I.%I ALTER COLUMN %I SET DEFAULT gen_random_uuid()',
                app_schema, entry.table_name, entry.column_name);
        END IF;
    END LOOP;
    FOREACH sequence_name IN ARRAY coalesce(old_sequences, ARRAY[]::text[]) LOOP
        EXECUTE format('DROP SEQUENCE %s', sequence_name);
    END LOOP;

    FOR entry IN SELECT * FROM jsonb_to_recordset(saved_foreign_keys) AS f(table_name text, name text, definition text) LOOP
        EXECUTE format('ALTER TABLE %I.%I ADD CONSTRAINT %I %s', app_schema, entry.table_name, entry.name, entry.definition);
    END LOOP;

    -- Retype tenant comparisons so indexed UUID columns can be used directly.
    DROP FUNCTION paylanggan_business_scope();
    CREATE FUNCTION paylanggan_business_scope() RETURNS uuid
    LANGUAGE sql STABLE AS $scope$
        SELECT CASE WHEN scope ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN scope::uuid END
        FROM (SELECT current_setting('app.business_id', true) AS scope) s
    $scope$;

    FOR entry IN SELECT * FROM jsonb_to_recordset(saved_policies) AS p(
        tablename text, policyname text, permissive text, cmd text, roles text[], qual text, with_check text) LOOP
        SELECT string_agg(CASE WHEN r = 'public' THEN 'PUBLIC' ELSE format('%I', r) END, ', ')
        INTO roles_sql FROM unnest(entry.roles) AS r;
        EXECUTE format('CREATE POLICY %I ON %I.%I AS %s FOR %s TO %s%s%s',
            entry.policyname, app_schema, entry.tablename, entry.permissive, entry.cmd, roles_sql,
            CASE WHEN entry.qual IS NULL THEN '' ELSE ' USING (' || replace(entry.qual, '::text = paylanggan_business_scope()', ' = paylanggan_business_scope()') || ')' END,
            CASE WHEN entry.with_check IS NULL THEN '' ELSE ' WITH CHECK (' || replace(entry.with_check, '::text = paylanggan_business_scope()', ' = paylanggan_business_scope()') || ')' END);
    END LOOP;
END
$migration$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION paylanggan_checkout_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id uuid;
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
-- +goose StatementEnd
CREATE TRIGGER checkout_owner BEFORE INSERT OR UPDATE OF invoice_id,business_id
ON checkout_sessions FOR EACH ROW EXECUTE FUNCTION paylanggan_checkout_owner();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION paylanggan_trial_card_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id uuid;
BEGIN
  SELECT c.business_id INTO owner_id FROM subscriptions s
  JOIN customers c ON c.id=s.customer_id WHERE s.id=NEW.subscription_id;
  IF owner_id IS NULL OR (NEW.business_id IS NOT NULL AND NEW.business_id<>owner_id) THEN
    RAISE EXCEPTION 'trial card business does not match subscription';
  END IF;
  NEW.business_id := owner_id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trial_card_owner BEFORE INSERT OR UPDATE OF subscription_id,business_id
ON trial_card_sessions FOR EACH ROW EXECUTE FUNCTION paylanggan_trial_card_owner();

-- Preserve the presentation order of items previously sorted by numeric ID.
ALTER TABLE invoice_items ADD COLUMN position INT NOT NULL DEFAULT 0;

-- +goose Down
-- No numeric ID mapping exists. Use a separate database for the old schema.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'UUID conversion cannot be reversed in place; use a separate database';
END $$;
-- +goose StatementEnd
