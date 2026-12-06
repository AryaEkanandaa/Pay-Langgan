-- +goose Up
-- Phase 2.3: a checkout payment that arrives for a platform invoice already
-- paid another way (Super Admin marked it paid, autopay, another session) is a
-- double payment. The session is kept for an operator to refund instead of
-- failing the webhook again and again.
ALTER TABLE platform_checkout_sessions DROP CONSTRAINT platform_checkout_sessions_status_check;
ALTER TABLE platform_checkout_sessions ADD CONSTRAINT platform_checkout_sessions_status_check
    CHECK (status IN ('creating','active','completed','expired','failed','review_required'));

-- +goose Down
UPDATE platform_checkout_sessions SET status='completed' WHERE status='review_required';
ALTER TABLE platform_checkout_sessions DROP CONSTRAINT platform_checkout_sessions_status_check;
ALTER TABLE platform_checkout_sessions ADD CONSTRAINT platform_checkout_sessions_status_check
    CHECK (status IN ('creating','active','completed','expired','failed'));
