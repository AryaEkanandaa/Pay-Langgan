-- +goose Up
-- Phase 6.6: invoice_email_deliveries and checkout_email_deliveries become
-- one table, email_deliveries. An invoice email is the event 'invoice_issued';
-- the other events are the ones the checkout table had. Every row keeps its
-- id, token nonce and token hash, so links already sent keep working.
--
-- On a database that already holds data, apply this with
-- Backend/.tmp/email-deliveries-migration: it runs this section in one
-- transaction (the old tables are locked while rows are copied), checks the
-- copy and records this version. This file is also what a new database runs.

CREATE TABLE email_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(30) NOT NULL,
    invoice_id UUID REFERENCES invoices(id) ON DELETE CASCADE,
    -- For an invoice email: the invoice's subscription.
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    business_name TEXT NOT NULL,
    customer_name TEXT NOT NULL,
    recipient TEXT NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Payment details shown in receipts and notices; '{}' for invoice emails.
    snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'queued',
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error VARCHAR(60),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    public_token VARCHAR(64),
    public_token_hash CHAR(64),
    token_nonce BYTEA,
    rendered_subject TEXT,
    rendered_html TEXT,
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '90 days'),
    CONSTRAINT email_deliveries_event_type_check CHECK (event_type IN
        ('invoice_issued','payment_succeeded','payment_failed','trial_started','trial_ending','invoice_due')),
    CONSTRAINT email_deliveries_invoice_check CHECK (
        (event_type IN ('invoice_issued','payment_succeeded','payment_failed','invoice_due') AND invoice_id IS NOT NULL)
        OR (event_type IN ('trial_started','trial_ending') AND invoice_id IS NULL)),
    CONSTRAINT email_deliveries_status_check CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled')),
    CONSTRAINT email_deliveries_token_nonce_check CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
    CONSTRAINT email_deliveries_token_source CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
        OR (public_token_hash IS NOT NULL AND status NOT IN ('queued','sending'))),
    -- One email per event and invoice: one invoice email per invoice, one
    -- receipt per paid invoice, one reminder per due invoice.
    CONSTRAINT email_deliveries_event_type_invoice_id_key UNIQUE (event_type, invoice_id),
    CONSTRAINT email_deliveries_public_token_key UNIQUE (public_token)
);
CREATE UNIQUE INDEX uq_email_deliveries_token_hash ON email_deliveries(public_token_hash);
CREATE UNIQUE INDEX uq_email_deliveries_trial_started ON email_deliveries(subscription_id) WHERE event_type = 'trial_started';
CREATE UNIQUE INDEX uq_email_deliveries_trial_ending ON email_deliveries(subscription_id) WHERE event_type = 'trial_ending';
-- Queue claim (both workers), retention (migration 74) and the email history.
CREATE INDEX idx_email_deliveries_queue ON email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_email_deliveries_rendered_sent ON email_deliveries(sent_at) WHERE rendered_html IS NOT NULL;
CREATE INDEX idx_email_deliveries_finished_created ON email_deliveries(created_at, id) WHERE status NOT IN ('queued','sending');
CREATE INDEX idx_email_deliveries_business ON email_deliveries(business_id, created_at DESC, id DESC);
CREATE INDEX idx_email_deliveries_invoice ON email_deliveries(invoice_id);
CREATE INDEX idx_email_deliveries_subscription ON email_deliveries(subscription_id);

INSERT INTO email_deliveries (id, event_type, invoice_id, subscription_id, business_id, business_name, customer_name,
    recipient, settings, status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at)
SELECT e.id, 'invoice_issued', e.invoice_id, i.subscription_id, e.business_id, e.business_name, e.customer_name,
    e.recipient, e.settings, e.status, e.attempts, e.last_error, e.next_attempt_at, e.public_token, e.public_token_hash, e.token_nonce,
    e.rendered_subject, e.rendered_html, e.sent_at, e.created_at, e.expires_at
  FROM invoice_email_deliveries e JOIN invoices i ON i.id = e.invoice_id;
INSERT INTO email_deliveries (id, event_type, invoice_id, subscription_id, business_id, business_name, customer_name,
    recipient, settings, snapshot, status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at)
SELECT id, event_type, invoice_id, subscription_id, business_id, business_name, customer_name,
    recipient, settings, snapshot, status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at
  FROM checkout_email_deliveries;
DO $$
DECLARE
    invoice_rows BIGINT; checkout_rows BIGINT; copied_invoice BIGINT; copied_checkout BIGINT;
BEGIN
    SELECT COUNT(*) INTO invoice_rows FROM invoice_email_deliveries;
    SELECT COUNT(*) INTO checkout_rows FROM checkout_email_deliveries;
    SELECT COUNT(*) FILTER (WHERE event_type = 'invoice_issued'), COUNT(*) FILTER (WHERE event_type <> 'invoice_issued')
      INTO copied_invoice, copied_checkout FROM email_deliveries;
    IF copied_invoice <> invoice_rows OR copied_checkout <> checkout_rows THEN
        RAISE EXCEPTION 'email_deliveries copy mismatch: invoice %/% checkout %/%', copied_invoice, invoice_rows, copied_checkout, checkout_rows;
    END IF;
END $$;
DROP TABLE invoice_email_deliveries;
DROP TABLE checkout_email_deliveries;

-- RLS: the stricter policy of the two old tables. The subscription belongs
-- to the business and the invoice, when there is one, to the subscription.
ALTER TABLE email_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON email_deliveries
    USING (business_id = paylanggan_business_scope()
        AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id = s.customer_id
                    WHERE s.id = email_deliveries.subscription_id AND c.business_id = paylanggan_business_scope())
        AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i
                    WHERE i.id = email_deliveries.invoice_id AND i.subscription_id = email_deliveries.subscription_id)))
    WITH CHECK (business_id = paylanggan_business_scope()
        AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id = s.customer_id
                    WHERE s.id = email_deliveries.subscription_id AND c.business_id = paylanggan_business_scope())
        AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i
                    WHERE i.id = email_deliveries.invoice_id AND i.subscription_id = email_deliveries.subscription_id)));
CREATE POLICY worker_scope ON email_deliveries TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY resolver_lookup ON email_deliveries FOR SELECT TO paylanggan_resolver USING (true);
CREATE POLICY platform_read ON email_deliveries FOR SELECT TO paylanggan_platform USING (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON email_deliveries TO paylanggan_tenant, paylanggan_worker;
-- The resolver maps a link token (hash) or an unsubscribe delivery id to its business.
GRANT SELECT (id, business_id, event_type, expires_at, public_token_hash) ON email_deliveries TO paylanggan_resolver;
-- The platform console counts failed emails per business.
GRANT SELECT (id, business_id, recipient, status, attempts, last_error, created_at, sent_at) ON email_deliveries TO paylanggan_platform;

-- +goose Down
-- The two tables as they stood after migrations 38-74, with every row back.
CREATE TABLE invoice_email_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL UNIQUE REFERENCES invoices(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    business_name TEXT NOT NULL,
    customer_name TEXT NOT NULL,
    recipient TEXT NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error VARCHAR(60),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    public_token VARCHAR(64) UNIQUE,
    public_token_hash CHAR(64),
    token_nonce BYTEA CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
    rendered_subject TEXT,
    rendered_html TEXT,
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '90 days'),
    CONSTRAINT invoice_email_token_source CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
        OR (public_token_hash IS NOT NULL AND status NOT IN ('queued','sending')))
);
CREATE TABLE checkout_email_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(30) NOT NULL CHECK (event_type IN ('payment_succeeded','payment_failed','trial_started','trial_ending','invoice_due')),
    invoice_id UUID REFERENCES invoices(id) ON DELETE CASCADE,
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    business_name TEXT NOT NULL,
    customer_name TEXT NOT NULL,
    recipient TEXT NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error VARCHAR(60),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    public_token VARCHAR(64) UNIQUE,
    public_token_hash CHAR(64),
    token_nonce BYTEA CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
    rendered_subject TEXT,
    rendered_html TEXT,
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '90 days'),
    CHECK ((event_type IN ('payment_succeeded','payment_failed','invoice_due') AND invoice_id IS NOT NULL)
        OR (event_type IN ('trial_started','trial_ending') AND invoice_id IS NULL)),
    UNIQUE (event_type, invoice_id),
    CONSTRAINT checkout_email_token_source CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
        OR (public_token_hash IS NOT NULL AND status NOT IN ('queued','sending')))
);
INSERT INTO invoice_email_deliveries (id, invoice_id, business_id, business_name, customer_name, recipient, settings,
    status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at)
SELECT id, invoice_id, business_id, business_name, customer_name, recipient, settings,
    status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at
  FROM email_deliveries WHERE event_type = 'invoice_issued';
INSERT INTO checkout_email_deliveries (id, event_type, invoice_id, subscription_id, business_id, business_name, customer_name,
    recipient, settings, snapshot, status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at)
SELECT id, event_type, invoice_id, subscription_id, business_id, business_name, customer_name,
    recipient, settings, snapshot, status, attempts, last_error, next_attempt_at, public_token, public_token_hash, token_nonce,
    rendered_subject, rendered_html, sent_at, created_at, expires_at
  FROM email_deliveries WHERE event_type <> 'invoice_issued';
DROP TABLE email_deliveries;

CREATE INDEX idx_invoice_email_queue ON invoice_email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_invoice_email_rendered_sent ON invoice_email_deliveries(sent_at) WHERE rendered_html IS NOT NULL;
CREATE INDEX idx_invoice_email_finished_created ON invoice_email_deliveries(created_at, id) WHERE status NOT IN ('queued','sending');
CREATE INDEX idx_invoice_email_business ON invoice_email_deliveries(business_id, invoice_id);
CREATE UNIQUE INDEX uq_invoice_email_token_hash ON invoice_email_deliveries(public_token_hash);
CREATE INDEX idx_checkout_email_queue ON checkout_email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_checkout_email_rendered_sent ON checkout_email_deliveries(sent_at) WHERE rendered_html IS NOT NULL;
CREATE INDEX idx_checkout_email_finished_created ON checkout_email_deliveries(created_at, id) WHERE status NOT IN ('queued','sending');
CREATE UNIQUE INDEX idx_checkout_trial_email ON checkout_email_deliveries(subscription_id) WHERE event_type = 'trial_started';
CREATE UNIQUE INDEX idx_trial_ending_email ON checkout_email_deliveries(subscription_id) WHERE event_type = 'trial_ending';
CREATE INDEX idx_checkout_email_deliveries_business_id ON checkout_email_deliveries(business_id);
CREATE INDEX idx_checkout_email_deliveries_invoice_id ON checkout_email_deliveries(invoice_id);
CREATE UNIQUE INDEX uq_checkout_email_token_hash ON checkout_email_deliveries(public_token_hash);

ALTER TABLE invoice_email_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_email_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON invoice_email_deliveries
    USING (business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id = i.subscription_id
        JOIN customers c ON c.id = s.customer_id WHERE i.id = invoice_email_deliveries.invoice_id AND c.business_id = paylanggan_business_scope()))
    WITH CHECK (business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM invoices i JOIN subscriptions s ON s.id = i.subscription_id
        JOIN customers c ON c.id = s.customer_id WHERE i.id = invoice_email_deliveries.invoice_id AND c.business_id = paylanggan_business_scope()));
CREATE POLICY worker_scope ON invoice_email_deliveries TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY resolver_lookup ON invoice_email_deliveries FOR SELECT TO paylanggan_resolver USING (true);
CREATE POLICY platform_read ON invoice_email_deliveries FOR SELECT TO paylanggan_platform USING (true);
ALTER TABLE checkout_email_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE checkout_email_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON checkout_email_deliveries
    USING (business_id = paylanggan_business_scope()
        AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id = s.customer_id
                    WHERE s.id = checkout_email_deliveries.subscription_id AND c.business_id = paylanggan_business_scope())
        AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i
                    WHERE i.id = checkout_email_deliveries.invoice_id AND i.subscription_id = checkout_email_deliveries.subscription_id)))
    WITH CHECK (business_id = paylanggan_business_scope()
        AND EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id = s.customer_id
                    WHERE s.id = checkout_email_deliveries.subscription_id AND c.business_id = paylanggan_business_scope())
        AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i
                    WHERE i.id = checkout_email_deliveries.invoice_id AND i.subscription_id = checkout_email_deliveries.subscription_id)));
CREATE POLICY worker_scope ON checkout_email_deliveries TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY resolver_lookup ON checkout_email_deliveries FOR SELECT TO paylanggan_resolver USING (true);
CREATE POLICY platform_read ON checkout_email_deliveries FOR SELECT TO paylanggan_platform USING (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON invoice_email_deliveries, checkout_email_deliveries TO paylanggan_tenant, paylanggan_worker;
GRANT SELECT (business_id, expires_at, public_token_hash) ON invoice_email_deliveries TO paylanggan_resolver;
GRANT SELECT (id, business_id, expires_at, public_token_hash) ON checkout_email_deliveries TO paylanggan_resolver;
GRANT SELECT (id, business_id, recipient, status, attempts, last_error, created_at, sent_at) ON invoice_email_deliveries TO paylanggan_platform;
GRANT SELECT (id, business_id, recipient, status, attempts, last_error, created_at, sent_at) ON checkout_email_deliveries TO paylanggan_platform;
