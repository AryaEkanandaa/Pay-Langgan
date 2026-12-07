-- +goose Up
-- Partial indexes for the daily retention job (cmd/worker -jobs=retention).
-- Each one covers only the rows a retention step still has to visit, so they
-- stay small once the backlog is cleared.
--
-- On a database that already holds data, create them without blocking writes
-- with Backend/.tmp/retention-index-migration (CREATE INDEX CONCURRENTLY, which
-- cannot run inside goose's transaction); it records this version afterwards.
-- This file creates them for a new database.

-- Rendered email bodies are cleared 90 days after sending.
CREATE INDEX IF NOT EXISTS idx_invoice_email_rendered_sent
    ON invoice_email_deliveries(sent_at) WHERE rendered_html IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_checkout_email_rendered_sent
    ON checkout_email_deliveries(sent_at) WHERE rendered_html IS NOT NULL;

-- Finished deliveries are deleted after a year.
CREATE INDEX IF NOT EXISTS idx_invoice_email_finished_created
    ON invoice_email_deliveries(created_at, id) WHERE status NOT IN ('queued', 'sending');
CREATE INDEX IF NOT EXISTS idx_checkout_email_finished_created
    ON checkout_email_deliveries(created_at, id) WHERE status NOT IN ('queued', 'sending');

-- Webhook logs and processed webhook events are deleted after 90 days.
CREATE INDEX IF NOT EXISTS idx_business_webhook_logs_received
    ON business_webhook_logs(received_at, id);
CREATE INDEX IF NOT EXISTS idx_webhook_events_processed_at
    ON webhook_events(processed_at, id) WHERE processed;

-- +goose Down
DROP INDEX IF EXISTS idx_webhook_events_processed_at;
DROP INDEX IF EXISTS idx_business_webhook_logs_received;
DROP INDEX IF EXISTS idx_checkout_email_finished_created;
DROP INDEX IF EXISTS idx_invoice_email_finished_created;
DROP INDEX IF EXISTS idx_checkout_email_rendered_sent;
DROP INDEX IF EXISTS idx_invoice_email_rendered_sent;
