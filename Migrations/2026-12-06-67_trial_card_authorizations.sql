-- +goose Up
-- Phase 3.8: a Midtrans trial card is verified by a small pre-authorization
-- (credit_card.type=authorize, save_token_id=true) that is cancelled right
-- away. The browser no longer reports a saved token: it comes only from
-- Midtrans (the charge response or a signed notification).
--
-- One row per authorization attempt. order_id is the Midtrans order_id, so
-- every attempt can be traced to its trial card session and looked up again
-- after a lost response.
CREATE TABLE trial_card_authorizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trial_card_session_id UUID NOT NULL REFERENCES trial_card_sessions(id),
    business_id UUID NOT NULL REFERENCES businesses(id),
    order_id VARCHAR(50) NOT NULL UNIQUE CHECK (order_id ~ '^trial_auth_[A-Za-z0-9_-]{16,39}$'),
    amount BIGINT NOT NULL CHECK (amount > 0),
    -- charging: request sent, outcome not known yet; pending: waiting for 3-D
    -- Secure; authorized: verified with the server key; failed: not usable.
    status VARCHAR(20) NOT NULL DEFAULT 'charging'
        CHECK (status IN ('charging','pending','authorized','failed')),
    transaction_id VARCHAR(64),
    authentication_url TEXT,
    saved_token_id TEXT,
    failure_reason VARCHAR(60),
    -- Held funds must be released. pending: cancel not confirmed yet and retried
    -- by payment maintenance; review: retries did not release it, a person must
    -- check it (maintenance still checks it once a day); cancelled / released:
    -- Midtrans reports the authorization cancelled or expired.
    cancel_status VARCHAR(20) NOT NULL DEFAULT 'not_needed'
        CHECK (cancel_status IN ('not_needed','pending','review','cancelled','released')),
    cancel_attempts INT NOT NULL DEFAULT 0 CHECK (cancel_attempts >= 0),
    next_cancel_at TIMESTAMPTZ,
    cancel_error VARCHAR(60),
    cancelled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (cancel_status NOT IN ('pending','review') OR next_cancel_at IS NOT NULL),
    CHECK (status <> 'authorized' OR transaction_id IS NOT NULL)
);
-- A browser retry can never start a second charge while one is open.
CREATE UNIQUE INDEX uq_trial_card_authorization_open
    ON trial_card_authorizations(trial_card_session_id) WHERE status IN ('charging','pending');
CREATE INDEX idx_trial_card_authorization_session ON trial_card_authorizations(trial_card_session_id, created_at);
CREATE INDEX idx_trial_card_authorization_business ON trial_card_authorizations(business_id, id);
CREATE INDEX idx_trial_card_authorization_cancel
    ON trial_card_authorizations(next_cancel_at, id) WHERE cancel_status IN ('pending','review');
CREATE INDEX idx_trial_card_authorization_open
    ON trial_card_authorizations(updated_at, id) WHERE status IN ('charging','pending');

ALTER TABLE trial_card_authorizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE trial_card_authorizations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trial_card_authorizations
    USING (business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM trial_card_sessions t
        WHERE t.id = trial_card_session_id AND t.business_id = paylanggan_business_scope()))
    WITH CHECK (business_id = paylanggan_business_scope() AND EXISTS (SELECT 1 FROM trial_card_sessions t
        WHERE t.id = trial_card_session_id AND t.business_id = paylanggan_business_scope()));
CREATE POLICY worker_scope ON trial_card_authorizations TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON trial_card_authorizations FOR SELECT TO paylanggan_platform USING (true);
-- Rows are kept as the record of money held on a customer's card: no DELETE.
GRANT SELECT, INSERT, UPDATE ON trial_card_authorizations TO paylanggan_tenant, paylanggan_worker;
GRANT SELECT ON trial_card_authorizations TO paylanggan_platform;

-- +goose Down
DROP TABLE trial_card_authorizations;
