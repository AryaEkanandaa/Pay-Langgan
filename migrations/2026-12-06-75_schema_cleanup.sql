-- +goose Up
-- Phase 6.1: schema cleanup.
--
-- On a database that already holds data, apply this with
-- Backend/.tmp/schema-cleanup-migration: it builds the indexes with
-- CREATE INDEX CONCURRENTLY (which cannot run inside goose's transaction),
-- drops the old retry index and the empty billing_queue table, and records
-- this version afterwards. This file is for a new database.

-- billing_queue was never used by the application (renewals are issued from
-- subscriptions directly). Refuse to drop it if it holds rows after all.
DO $$
BEGIN
    IF to_regclass('billing_queue') IS NOT NULL AND EXISTS (SELECT 1 FROM billing_queue) THEN
        RAISE EXCEPTION 'billing_queue still holds rows; inspect them before dropping the table';
    END IF;
END $$;
DROP TABLE IF EXISTS billing_queue;

-- Foreign keys without an index: deleting or updating the referenced row
-- (a payment method, a user, a business) scans the whole referencing table.
CREATE INDEX IF NOT EXISTS idx_subscription_autopay_payment_method
    ON subscription_autopay(payment_method_id);
CREATE INDEX IF NOT EXISTS idx_subscription_autopay_updated_by
    ON subscription_autopay(updated_by);
CREATE INDEX IF NOT EXISTS idx_autopay_charges_payment_method
    ON autopay_charges(payment_method_id);
CREATE INDEX IF NOT EXISTS idx_platform_audit_logs_actor
    ON platform_audit_logs(actor_id);
CREATE INDEX IF NOT EXISTS idx_pricing_approvals_requested_by
    ON pricing_approvals(requested_by);
CREATE INDEX IF NOT EXISTS idx_pricing_approvals_decided_by
    ON pricing_approvals(decided_by);
CREATE INDEX IF NOT EXISTS idx_referral_urls_business
    ON referral_urls(business_id);

-- Webhook retry inbox for every provider. The old idx_webhook_retry only
-- covered provider 'xendit'; each retry query filters on one provider and
-- orders by (next_attempt_at, id), so the provider leads the key.
CREATE INDEX IF NOT EXISTS idx_webhook_events_retry
    ON webhook_events(provider, next_attempt_at, id) WHERE processed = FALSE AND dead_letter_at IS NULL;
DROP INDEX IF EXISTS idx_webhook_retry;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_webhook_retry ON webhook_events(next_attempt_at, id)
    WHERE provider = 'xendit' AND processed = FALSE AND dead_letter_at IS NULL;
DROP INDEX IF EXISTS idx_webhook_events_retry;
DROP INDEX IF EXISTS idx_referral_urls_business;
DROP INDEX IF EXISTS idx_pricing_approvals_decided_by;
DROP INDEX IF EXISTS idx_pricing_approvals_requested_by;
DROP INDEX IF EXISTS idx_platform_audit_logs_actor;
DROP INDEX IF EXISTS idx_autopay_charges_payment_method;
DROP INDEX IF EXISTS idx_subscription_autopay_updated_by;
DROP INDEX IF EXISTS idx_subscription_autopay_payment_method;

-- billing_queue as it stood after migrations 51 and 54 (empty).
CREATE TABLE billing_queue (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    scheduled_at TIMESTAMP NOT NULL DEFAULT NOW(),
    processed BOOLEAN NOT NULL DEFAULT FALSE,
    retry_count INT NOT NULL DEFAULT 0,
    last_error TEXT,
    processed_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_billing_queue_processed ON billing_queue(processed);
CREATE INDEX idx_billing_queue_scheduled_at ON billing_queue(scheduled_at);
CREATE INDEX idx_billing_queue_subscription_id ON billing_queue(subscription_id);
ALTER TABLE billing_queue ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing_queue FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON billing_queue
    USING (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()))
    WITH CHECK (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()));
CREATE POLICY worker_scope ON billing_queue TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON billing_queue FOR SELECT TO paylanggan_platform USING (true);
-- Migration 52 revoked the platform role's blanket SELECT, so it gets none here.
GRANT SELECT, INSERT, UPDATE, DELETE ON billing_queue TO paylanggan_tenant, paylanggan_worker;
