-- +goose Up
-- Sales no longer cancel subscriptions directly: a cancellation by sales is a
-- request in pricing_approvals (entity_type 'subscription', change kind
-- 'cancel') that an admin approves or rejects, next to the price requests.
-- 'subscription' is longer than the old VARCHAR(10); widening a VARCHAR does
-- not rewrite the table.
ALTER TABLE pricing_approvals ALTER COLUMN entity_type TYPE VARCHAR(20);
ALTER TABLE pricing_approvals DROP CONSTRAINT pricing_approvals_entity_type_check;
ALTER TABLE pricing_approvals ADD CONSTRAINT pricing_approvals_entity_type_check
    CHECK (entity_type IN ('coupon','plan','add_on','subscription'));

-- +goose Down
DELETE FROM pricing_approvals WHERE entity_type = 'subscription';
ALTER TABLE pricing_approvals DROP CONSTRAINT pricing_approvals_entity_type_check;
ALTER TABLE pricing_approvals ALTER COLUMN entity_type TYPE VARCHAR(10);
ALTER TABLE pricing_approvals ADD CONSTRAINT pricing_approvals_entity_type_check
    CHECK (entity_type IN ('coupon','plan','add_on'));
