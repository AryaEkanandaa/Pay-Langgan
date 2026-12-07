-- +goose Up
-- Phase 4.1: money changes made by sales wait for an admin.
--
-- A coupon, plan or add-on created by sales is stored with approval_status
-- 'pending' and cannot be used anywhere until an admin approves it; a
-- rejected one stays unusable and can only be deleted. A price change that
-- sales makes to an existing plan, add-on or coupon is stored here as a
-- pending request and applied only when an admin approves it. Admins create
-- and change prices directly. Existing rows stay usable ('approved').
ALTER TABLE coupons ADD COLUMN approval_status VARCHAR(10) NOT NULL DEFAULT 'approved'
    CHECK (approval_status IN ('pending','approved','rejected'));
ALTER TABLE plans ADD COLUMN approval_status VARCHAR(10) NOT NULL DEFAULT 'approved'
    CHECK (approval_status IN ('pending','approved','rejected'));
ALTER TABLE add_ons ADD COLUMN approval_status VARCHAR(10) NOT NULL DEFAULT 'approved'
    CHECK (approval_status IN ('pending','approved','rejected'));

CREATE TABLE pricing_approvals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id),
    entity_type VARCHAR(10) NOT NULL CHECK (entity_type IN ('coupon','plan','add_on')),
    -- The coupon, plan or add-on concerned. No foreign key: it points to one
    -- of three tables, and the request stays as a record if the item is
    -- deleted. NULL is allowed for a request that does not name an item yet.
    entity_id UUID,
    -- {"kind": "create"|"update", "label": "...", "before": {...}, "after": {...}}
    change JSONB NOT NULL CHECK (jsonb_typeof(change) = 'object' AND change ? 'after'),
    status VARCHAR(10) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
    requested_by UUID REFERENCES users(id) ON DELETE SET NULL,
    decided_by UUID REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((status = 'pending') = (decided_at IS NULL))
);
-- One open request per item: a second one would be decided against stale values.
CREATE UNIQUE INDEX uq_pricing_approval_pending
    ON pricing_approvals(business_id, entity_type, entity_id) WHERE status = 'pending';
CREATE INDEX idx_pricing_approvals_business
    ON pricing_approvals(business_id, status, created_at DESC, id DESC);

ALTER TABLE pricing_approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE pricing_approvals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pricing_approvals
    USING (business_id = paylanggan_business_scope()
        AND (requested_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = requested_by AND u.business_id = paylanggan_business_scope()))
        AND (decided_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = decided_by AND u.business_id = paylanggan_business_scope())))
    WITH CHECK (business_id = paylanggan_business_scope()
        AND (requested_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = requested_by AND u.business_id = paylanggan_business_scope()))
        AND (decided_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = decided_by AND u.business_id = paylanggan_business_scope())));
CREATE POLICY worker_scope ON pricing_approvals TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON pricing_approvals FOR SELECT TO paylanggan_platform USING (true);
-- Requests are kept as the record of who asked and who decided: no DELETE.
GRANT SELECT, INSERT, UPDATE ON pricing_approvals TO paylanggan_tenant, paylanggan_worker;
GRANT SELECT ON pricing_approvals TO paylanggan_platform;

-- +goose Down
DROP TABLE pricing_approvals;
ALTER TABLE add_ons DROP COLUMN approval_status;
ALTER TABLE plans DROP COLUMN approval_status;
ALTER TABLE coupons DROP COLUMN approval_status;
