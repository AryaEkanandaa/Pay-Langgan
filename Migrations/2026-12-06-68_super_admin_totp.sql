-- +goose Up
-- Phase 3.9: Super Admins sign in with a password and a code from an
-- authenticator app (TOTP). The secret is sealed by the API's secret vault
-- (internal/secretvault, bound to the user ID), never stored in plain text.
-- Enrolment and recovery: go run ./cmd/create-super-admin -enroll-totp.
ALTER TABLE users
    ADD COLUMN totp_secret BYTEA,
    ADD COLUMN totp_enabled_at TIMESTAMPTZ,
    -- Last time step used to sign in: a code is accepted once.
    ADD COLUMN totp_last_step BIGINT;
ALTER TABLE users ADD CONSTRAINT users_totp_super_admin
    CHECK (totp_secret IS NULL OR role = 'super_admin');
ALTER TABLE users ADD CONSTRAINT users_totp_enabled
    CHECK ((totp_secret IS NULL) = (totp_enabled_at IS NULL));

-- +goose Down
ALTER TABLE users DROP CONSTRAINT users_totp_enabled;
ALTER TABLE users DROP CONSTRAINT users_totp_super_admin;
ALTER TABLE users DROP COLUMN totp_last_step, DROP COLUMN totp_enabled_at, DROP COLUMN totp_secret;
