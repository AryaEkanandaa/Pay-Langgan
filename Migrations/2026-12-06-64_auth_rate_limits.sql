-- +goose Up
-- Phase 3.1: sign-in and sign-up are rate limited in checkout_rate_limits,
-- the bucket table the checkout and embed limiters already use. Those run on
-- the tenant pool; login and signup run on the identity pool, which had no
-- access to the table. The table holds only SHA-256 bucket hashes and a
-- counter. Identity needs no DELETE: the maintenance job removes old buckets.
GRANT SELECT, INSERT, UPDATE ON checkout_rate_limits TO paylanggan_identity;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE ON checkout_rate_limits FROM paylanggan_identity;
