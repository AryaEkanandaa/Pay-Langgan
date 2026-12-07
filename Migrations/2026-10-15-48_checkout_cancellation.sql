-- +goose Up
ALTER TABLE checkout_sessions DROP CONSTRAINT chk_checkout_sessions_status;
ALTER TABLE checkout_sessions ADD CONSTRAINT chk_checkout_sessions_status
  CHECK (status IN ('created','creating','active','completed','expired','failed','cancelled'));

ALTER TABLE trial_card_sessions DROP CONSTRAINT trial_card_sessions_status_check;
ALTER TABLE trial_card_sessions ADD CONSTRAINT trial_card_sessions_status_check
  CHECK (status IN ('created','creating','active','completed','expired','cancelled'));

-- +goose Down
-- Rolling back would rewrite cancelled sessions as 'expired'. Refuse while any exist.
DO $$
DECLARE
    checkouts BIGINT; trials BIGINT;
BEGIN
    SELECT COUNT(*) INTO checkouts FROM checkout_sessions WHERE status='cancelled';
    SELECT COUNT(*) INTO trials FROM trial_card_sessions WHERE status='cancelled';
    IF checkouts + trials > 0 THEN
        RAISE EXCEPTION 'Cannot roll back migration 48: % checkout sessions and % trial card sessions are cancelled and would become expired',
            checkouts, trials;
    END IF;
END $$;
UPDATE checkout_sessions SET status='expired' WHERE status='cancelled';
UPDATE trial_card_sessions SET status='expired' WHERE status='cancelled';
ALTER TABLE trial_card_sessions DROP CONSTRAINT trial_card_sessions_status_check;
ALTER TABLE trial_card_sessions ADD CONSTRAINT trial_card_sessions_status_check
  CHECK (status IN ('created','creating','active','completed','expired'));
ALTER TABLE checkout_sessions DROP CONSTRAINT chk_checkout_sessions_status;
ALTER TABLE checkout_sessions ADD CONSTRAINT chk_checkout_sessions_status
  CHECK (status IN ('created','creating','active','completed','expired','failed'));
