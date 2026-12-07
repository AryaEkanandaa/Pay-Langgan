-- +goose Up
-- T-B: every coupon has a duration.
--   once       the discount is on the first invoice only (default for new coupons)
--   repeating  the discount is on duration_cycles invoices
--   forever    the discount is on every invoice
-- Existing coupons become forever, so running bills do not suddenly go up;
-- an admin can change each coupon afterwards.
--
-- A subscription keeps its own copy of the duration and the number of
-- discounted invoices still left (remaining_cycles, NULL = forever). Issuing
-- an invoice that carries the discount takes one from it in the same
-- transaction; last_period_start records which period took it, so issuing the
-- same period again never takes a second one. Changing a coupon later only
-- affects subscriptions that use it afterwards.
--
-- Deleting a coupon no longer touches subscriptions: the coupon is marked
-- deleted (deleted_at) and can no longer be applied, while subscriptions that
-- use it keep their discount. Its code can be used again by a new coupon.
-- Check the data first with Backend/.tmp/coupon-duration-migration (check mode).
ALTER TABLE coupons ADD COLUMN duration VARCHAR(10) NOT NULL DEFAULT 'forever';
ALTER TABLE coupons ALTER COLUMN duration SET DEFAULT 'once';
ALTER TABLE coupons ADD COLUMN duration_cycles INTEGER;
ALTER TABLE coupons ADD CONSTRAINT coupons_duration_check CHECK (
    (duration = 'repeating' AND duration_cycles BETWEEN 1 AND 120)
    OR (duration IN ('once', 'forever') AND duration_cycles IS NULL));
ALTER TABLE coupons ADD COLUMN deleted_at TIMESTAMPTZ;
DROP INDEX ux_coupons_business_code;
CREATE UNIQUE INDEX ux_coupons_business_code ON coupons (business_id, code) WHERE deleted_at IS NULL;

ALTER TABLE subscription_coupons ADD COLUMN duration VARCHAR(10) NOT NULL DEFAULT 'forever';
ALTER TABLE subscription_coupons ALTER COLUMN duration DROP DEFAULT;
ALTER TABLE subscription_coupons ADD COLUMN duration_cycles INTEGER;
ALTER TABLE subscription_coupons ADD COLUMN remaining_cycles INTEGER;
ALTER TABLE subscription_coupons ADD COLUMN last_period_start TIMESTAMP;
ALTER TABLE subscription_coupons ADD CONSTRAINT subscription_coupons_duration_check CHECK (
    (duration = 'forever' AND duration_cycles IS NULL AND remaining_cycles IS NULL)
    OR (duration = 'once' AND duration_cycles IS NULL AND remaining_cycles BETWEEN 0 AND 1)
    OR (duration = 'repeating' AND duration_cycles BETWEEN 1 AND 120 AND remaining_cycles BETWEEN 0 AND duration_cycles));

-- Every way of attaching a coupon (dashboard, checkout, embed) copies the
-- coupon's duration here, so no path can forget it.
-- +goose StatementBegin
CREATE FUNCTION subscription_coupons_copy_duration() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.duration IS NULL THEN
        SELECT c.duration, c.duration_cycles,
               CASE c.duration WHEN 'once' THEN 1 WHEN 'repeating' THEN c.duration_cycles END
        INTO NEW.duration, NEW.duration_cycles, NEW.remaining_cycles
        FROM coupons c WHERE c.id = NEW.coupon_id;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER subscription_coupons_copy_duration BEFORE INSERT ON subscription_coupons
    FOR EACH ROW EXECUTE FUNCTION subscription_coupons_copy_duration();

ALTER TABLE subscription_coupons DROP CONSTRAINT subscription_coupons_coupon_id_fkey;
ALTER TABLE subscription_coupons ADD CONSTRAINT subscription_coupons_coupon_id_fkey
    FOREIGN KEY (coupon_id) REFERENCES coupons(id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE subscription_coupons DROP CONSTRAINT subscription_coupons_coupon_id_fkey;
ALTER TABLE subscription_coupons ADD CONSTRAINT subscription_coupons_coupon_id_fkey
    FOREIGN KEY (coupon_id) REFERENCES coupons(id) ON DELETE CASCADE;
DROP TRIGGER subscription_coupons_copy_duration ON subscription_coupons;
DROP FUNCTION subscription_coupons_copy_duration();
ALTER TABLE subscription_coupons DROP CONSTRAINT subscription_coupons_duration_check;
ALTER TABLE subscription_coupons DROP COLUMN last_period_start;
ALTER TABLE subscription_coupons DROP COLUMN remaining_cycles;
ALTER TABLE subscription_coupons DROP COLUMN duration_cycles;
ALTER TABLE subscription_coupons DROP COLUMN duration;
DELETE FROM coupons WHERE deleted_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM subscription_coupons sc WHERE sc.coupon_id = coupons.id);
DROP INDEX ux_coupons_business_code;
CREATE UNIQUE INDEX ux_coupons_business_code ON coupons (business_id, code);
ALTER TABLE coupons DROP COLUMN deleted_at;
ALTER TABLE coupons DROP CONSTRAINT coupons_duration_check;
ALTER TABLE coupons DROP COLUMN duration_cycles;
ALTER TABLE coupons DROP COLUMN duration;
