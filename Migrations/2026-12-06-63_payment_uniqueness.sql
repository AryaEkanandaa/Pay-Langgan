-- +goose Up
-- Phase 2.7: the database refuses to record one payment twice.
-- A provider transaction (Xendit payment session or payment, Midtrans
-- transaction, autopay charge) belongs to exactly one payment row, and an
-- invoice has at most one payment waiting for its outcome at a time.
-- Run Backend/.tmp/payment-dupes-migration first on a database with data: it
-- lists rows that would violate these indexes.
CREATE UNIQUE INDEX uq_payments_provider_transaction
    ON payments (provider, provider_transaction_id)
    WHERE provider_transaction_id IS NOT NULL;

CREATE UNIQUE INDEX uq_payments_invoice_pending
    ON payments (invoice_id)
    WHERE status = 'pending';

-- +goose Down
DROP INDEX IF EXISTS uq_payments_invoice_pending;
DROP INDEX IF EXISTS uq_payments_provider_transaction;
