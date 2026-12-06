-- +goose Up
-- T-A: a customer with billing history is archived, never deleted.
-- archived_at hides the customer from the customer list and pickers and stops
-- new subscriptions; restoring clears it. Deleting stays possible only for a
-- customer without subscriptions (and so without invoices or payments).
--
-- The money tables no longer follow a deleted parent: deleting a customer,
-- subscription or invoice that still has history is refused by the database
-- (RESTRICT) instead of silently removing invoices and payments. Rows that only
-- exist for an invoice (items, checkout sessions, email deliveries) keep
-- CASCADE: they cannot be reached while the invoice itself is protected.
-- Check the data first with Backend/.tmp/customer-archive-migration (check mode).
ALTER TABLE customers ADD COLUMN archived_at TIMESTAMPTZ;
-- The Super Admin console reads customers with a column grant (migration 65).
GRANT SELECT (archived_at) ON customers TO paylanggan_platform;

ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_customer_id_fkey;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_customer_id_fkey
    FOREIGN KEY (customer_id) REFERENCES customers(id) ON DELETE RESTRICT;
ALTER TABLE invoices DROP CONSTRAINT invoices_subscription_id_fkey;
ALTER TABLE invoices ADD CONSTRAINT invoices_subscription_id_fkey
    FOREIGN KEY (subscription_id) REFERENCES subscriptions(id) ON DELETE RESTRICT;
ALTER TABLE payments DROP CONSTRAINT payments_invoice_id_fkey;
ALTER TABLE payments ADD CONSTRAINT payments_invoice_id_fkey
    FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE RESTRICT;
ALTER TABLE payment_attempts DROP CONSTRAINT payment_attempts_invoice_id_fkey;
ALTER TABLE payment_attempts ADD CONSTRAINT payment_attempts_invoice_id_fkey
    FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE payment_attempts DROP CONSTRAINT payment_attempts_invoice_id_fkey;
ALTER TABLE payment_attempts ADD CONSTRAINT payment_attempts_invoice_id_fkey
    FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE CASCADE;
ALTER TABLE payments DROP CONSTRAINT payments_invoice_id_fkey;
ALTER TABLE payments ADD CONSTRAINT payments_invoice_id_fkey
    FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE CASCADE;
ALTER TABLE invoices DROP CONSTRAINT invoices_subscription_id_fkey;
ALTER TABLE invoices ADD CONSTRAINT invoices_subscription_id_fkey
    FOREIGN KEY (subscription_id) REFERENCES subscriptions(id) ON DELETE CASCADE;
ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_customer_id_fkey;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_customer_id_fkey
    FOREIGN KEY (customer_id) REFERENCES customers(id) ON DELETE CASCADE;
REVOKE SELECT (archived_at) ON customers FROM paylanggan_platform;
ALTER TABLE customers DROP COLUMN archived_at;
