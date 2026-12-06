-- +goose Up
-- Phase 3.4: customer link tokens are no longer stored. A row keeps a random
-- nonce; the API rebuilds the token as HMAC(JWT_SECRET, kind, nonce)
-- (internal/services/publiclink) and looks rows up by the SHA-256 hash of
-- the token, as checkout_sessions already does.
--
-- Rows created before this migration keep their plaintext token for now:
-- the hash below is computed from it, so links already sent keep working.
-- Backend/.tmp/public-token-hash-migration "clear" empties the plaintext of
-- rows that will not be rendered again, once the new API is running.
ALTER TABLE invoice_email_deliveries
  ADD COLUMN public_token_hash CHAR(64),
  ADD COLUMN token_nonce BYTEA CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
  ALTER COLUMN public_token DROP NOT NULL;
ALTER TABLE checkout_email_deliveries
  ADD COLUMN public_token_hash CHAR(64),
  ADD COLUMN token_nonce BYTEA CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
  ALTER COLUMN public_token DROP NOT NULL;
ALTER TABLE trial_card_sessions
  ADD COLUMN public_token_hash CHAR(64),
  ADD COLUMN token_nonce BYTEA CHECK (token_nonce IS NULL OR length(token_nonce) = 32),
  ALTER COLUMN public_token DROP NOT NULL;

UPDATE invoice_email_deliveries SET public_token_hash = encode(sha256(convert_to(public_token, 'UTF8')), 'hex')
 WHERE public_token IS NOT NULL;
UPDATE checkout_email_deliveries SET public_token_hash = encode(sha256(convert_to(public_token, 'UTF8')), 'hex')
 WHERE public_token IS NOT NULL;
UPDATE trial_card_sessions SET public_token_hash = encode(sha256(convert_to(public_token, 'UTF8')), 'hex')
 WHERE public_token IS NOT NULL;

-- A row that may still be rendered can produce its link. Old rows that will
-- not be rendered again ("clear") keep only the hash, so the link already
-- sent keeps working; queueing such a row again gives it a new nonce.
ALTER TABLE invoice_email_deliveries ADD CONSTRAINT invoice_email_token_source
  CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
    OR (public_token_hash IS NOT NULL AND status NOT IN ('queued','sending')));
ALTER TABLE checkout_email_deliveries ADD CONSTRAINT checkout_email_token_source
  CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
    OR (public_token_hash IS NOT NULL AND status NOT IN ('queued','sending')));
ALTER TABLE trial_card_sessions ADD CONSTRAINT trial_card_token_source
  CHECK (token_nonce IS NOT NULL OR public_token IS NOT NULL
    OR status IN ('completed','expired'));
-- A trial card link is returned when it is created, so its hash is always
-- known. Email hashes are written by the worker when it renders the link.
ALTER TABLE trial_card_sessions ADD CONSTRAINT trial_card_token_hash CHECK (public_token_hash IS NOT NULL);

CREATE UNIQUE INDEX uq_invoice_email_token_hash ON invoice_email_deliveries(public_token_hash);
CREATE UNIQUE INDEX uq_checkout_email_token_hash ON checkout_email_deliveries(public_token_hash);
CREATE UNIQUE INDEX uq_trial_card_token_hash ON trial_card_sessions(public_token_hash);

-- The resolver routes public links by hash only.
REVOKE SELECT (public_token) ON invoice_email_deliveries, checkout_email_deliveries, trial_card_sessions
 FROM paylanggan_resolver;
GRANT SELECT (public_token_hash) ON invoice_email_deliveries, checkout_email_deliveries, trial_card_sessions
 TO paylanggan_resolver;

-- +goose Down
-- Only possible before "clear": rows whose plaintext was emptied, or rows
-- created by the new API, have no public_token to restore.
REVOKE SELECT (public_token_hash) ON invoice_email_deliveries, checkout_email_deliveries, trial_card_sessions
 FROM paylanggan_resolver;
GRANT SELECT (public_token) ON invoice_email_deliveries, checkout_email_deliveries, trial_card_sessions
 TO paylanggan_resolver;
DROP INDEX uq_trial_card_token_hash;
DROP INDEX uq_checkout_email_token_hash;
DROP INDEX uq_invoice_email_token_hash;
ALTER TABLE trial_card_sessions DROP CONSTRAINT trial_card_token_hash, DROP CONSTRAINT trial_card_token_source,
  DROP COLUMN token_nonce, DROP COLUMN public_token_hash, ALTER COLUMN public_token SET NOT NULL;
ALTER TABLE checkout_email_deliveries DROP CONSTRAINT checkout_email_token_source,
  DROP COLUMN token_nonce, DROP COLUMN public_token_hash, ALTER COLUMN public_token SET NOT NULL;
ALTER TABLE invoice_email_deliveries DROP CONSTRAINT invoice_email_token_source,
  DROP COLUMN token_nonce, DROP COLUMN public_token_hash, ALTER COLUMN public_token SET NOT NULL;
