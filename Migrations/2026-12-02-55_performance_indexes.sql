-- +goose Up
-- Indexes for foreign keys and lookups that had no supporting index.
-- PostgreSQL does not index foreign key columns automatically. Without these
-- indexes, listing child rows (for example plans of a product) and deleting a
-- parent row scan the whole child table, and the RLS policies that join through
-- these tables do more work as data grows.
CREATE INDEX IF NOT EXISTS idx_products_service_id ON products(service_id);
CREATE INDEX IF NOT EXISTS idx_plans_product_id ON plans(product_id);
CREATE INDEX IF NOT EXISTS idx_add_ons_product_id ON add_ons(product_id);
CREATE INDEX IF NOT EXISTS idx_subscription_add_ons_subscription_id ON subscription_add_ons(subscription_id);
CREATE INDEX IF NOT EXISTS idx_subscription_add_ons_add_on_id ON subscription_add_ons(add_on_id);
CREATE INDEX IF NOT EXISTS idx_payment_methods_customer_id ON payment_methods(customer_id);
CREATE INDEX IF NOT EXISTS idx_checkout_sessions_payment_id ON checkout_sessions(payment_id);
CREATE INDEX IF NOT EXISTS idx_merchant_orders_plan_id ON merchant_orders(plan_id);
CREATE INDEX IF NOT EXISTS idx_merchant_embed_site_plans_plan_id ON merchant_embed_site_plans(plan_id);
CREATE INDEX IF NOT EXISTS idx_checkout_email_deliveries_business_id ON checkout_email_deliveries(business_id);
CREATE INDEX IF NOT EXISTS idx_checkout_email_deliveries_invoice_id ON checkout_email_deliveries(invoice_id);
CREATE INDEX IF NOT EXISTS idx_customer_portal_sessions_site_id ON customer_portal_sessions(site_id);
CREATE INDEX IF NOT EXISTS idx_portal_checkout_access_checkout_id ON portal_checkout_access(checkout_id);

-- Dashboard counts and subscription lists filter subscriptions by customer and
-- status together.
CREATE INDEX IF NOT EXISTS idx_subscriptions_customer_status ON subscriptions(customer_id, status);

-- Password reset looks users up with lower(email); the unique index on email
-- cannot serve that expression.
CREATE INDEX IF NOT EXISTS idx_users_lower_email ON users(lower(email));

-- +goose Down
DROP INDEX IF EXISTS idx_users_lower_email;
DROP INDEX IF EXISTS idx_subscriptions_customer_status;
DROP INDEX IF EXISTS idx_portal_checkout_access_checkout_id;
DROP INDEX IF EXISTS idx_customer_portal_sessions_site_id;
DROP INDEX IF EXISTS idx_checkout_email_deliveries_invoice_id;
DROP INDEX IF EXISTS idx_checkout_email_deliveries_business_id;
DROP INDEX IF EXISTS idx_merchant_embed_site_plans_plan_id;
DROP INDEX IF EXISTS idx_merchant_orders_plan_id;
DROP INDEX IF EXISTS idx_checkout_sessions_payment_id;
DROP INDEX IF EXISTS idx_payment_methods_customer_id;
DROP INDEX IF EXISTS idx_subscription_add_ons_add_on_id;
DROP INDEX IF EXISTS idx_subscription_add_ons_subscription_id;
DROP INDEX IF EXISTS idx_add_ons_product_id;
DROP INDEX IF EXISTS idx_plans_product_id;
DROP INDEX IF EXISTS idx_products_service_id;
