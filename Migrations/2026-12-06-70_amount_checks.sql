-- +goose Up
-- Phase 4.2: amounts and prices are never negative. The application already
-- refuses them (whole rupiah from 1 to Rp9.999.999.999 for prices, see
-- utils.WholeRupiah); this makes the database refuse them too. Check existing
-- data first with Backend/.tmp/amount-checks-migration (check mode): adding a
-- constraint fails if any row breaks it.
ALTER TABLE invoices ADD CONSTRAINT invoices_amount_nonnegative CHECK (amount >= 0);
ALTER TABLE payments ADD CONSTRAINT payments_amount_nonnegative CHECK (amount >= 0);
ALTER TABLE plans ADD CONSTRAINT plans_price_nonnegative CHECK (price >= 0);
ALTER TABLE add_ons ADD CONSTRAINT add_ons_price_nonnegative CHECK (price >= 0);

-- +goose Down
ALTER TABLE add_ons DROP CONSTRAINT add_ons_price_nonnegative;
ALTER TABLE plans DROP CONSTRAINT plans_price_nonnegative;
ALTER TABLE payments DROP CONSTRAINT payments_amount_nonnegative;
ALTER TABLE invoices DROP CONSTRAINT invoices_amount_nonnegative;
