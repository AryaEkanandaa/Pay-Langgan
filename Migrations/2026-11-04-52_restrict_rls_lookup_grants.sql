-- +goose Up
-- Resolver only maps public identifiers to a business. It must never read
-- encrypted gateway credentials or unrelated customer data.
REVOKE SELECT ON businesses,checkout_sessions,trial_card_sessions,merchant_api_keys,
 merchant_embed_sites,business_payment_gateways,invoice_email_deliveries,
 checkout_email_deliveries,portal_checkout_access FROM paylanggan_resolver;
GRANT SELECT (business_id,public_token_hash,reference_id,id) ON checkout_sessions TO paylanggan_resolver;
GRANT SELECT (business_id,public_token,reference_id) ON trial_card_sessions TO paylanggan_resolver;
GRANT SELECT (checkout_id,token_hash,expires_at) ON portal_checkout_access TO paylanggan_resolver;
GRANT SELECT (business_id,public_token,expires_at) ON invoice_email_deliveries,checkout_email_deliveries TO paylanggan_resolver;
GRANT SELECT (business_id,public_id,revoked_at) ON merchant_embed_sites TO paylanggan_resolver;
GRANT SELECT (business_id,key_hash,revoked_at) ON merchant_api_keys TO paylanggan_resolver;
GRANT SELECT (business_id,webhook_id) ON business_payment_gateways TO paylanggan_resolver;

-- Super Admin's dashboard needs a few aggregate inputs and its session
-- version. Column grants prevent access to password hashes or gateway keys.
DO $$ BEGIN
  EXECUTE format('REVOKE SELECT ON ALL TABLES IN SCHEMA %I FROM paylanggan_platform', current_schema());
END $$;
GRANT SELECT (id,password_version) ON users TO paylanggan_platform;
GRANT SELECT (id,deleted) ON businesses TO paylanggan_platform;
GRANT SELECT (business_id,status) ON platform_subscriptions TO paylanggan_platform;
GRANT SELECT (amount,status,paid_at) ON platform_invoices TO paylanggan_platform;
GRANT SELECT (status,updated_at) ON platform_autopay_charges TO paylanggan_platform;

-- +goose Down
REVOKE SELECT ON checkout_sessions,trial_card_sessions,portal_checkout_access,
 invoice_email_deliveries,checkout_email_deliveries,merchant_embed_sites,
 merchant_api_keys,business_payment_gateways FROM paylanggan_resolver;
GRANT SELECT ON businesses,checkout_sessions,trial_card_sessions,merchant_api_keys,
 merchant_embed_sites,business_payment_gateways,invoice_email_deliveries,
 checkout_email_deliveries,portal_checkout_access TO paylanggan_resolver;
DO $$ BEGIN
  EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO paylanggan_platform', current_schema());
END $$;
