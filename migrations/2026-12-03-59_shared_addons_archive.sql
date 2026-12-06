-- +goose Up
-- Add-ons belong to a service and are attached to any of its products.
-- product_add_ons records each attachment and how it is offered:
--   mandatory   always included in a new subscription and in checkout
--   recommended offered first and labelled as recommended
--   optional    offered as a normal choice
-- Products, plans and add-ons can be archived: hidden from new sales while
-- existing subscriptions keep using them.
ALTER TABLE add_ons ADD COLUMN service_id UUID REFERENCES services(id) ON DELETE CASCADE;
UPDATE add_ons a SET service_id = p.service_id FROM products p WHERE p.id = a.product_id;
ALTER TABLE add_ons ALTER COLUMN service_id SET NOT NULL;
CREATE INDEX idx_add_ons_service_id ON add_ons(service_id);

CREATE TABLE product_add_ons (
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    add_on_id UUID NOT NULL REFERENCES add_ons(id) ON DELETE CASCADE,
    attachment VARCHAR(20) NOT NULL DEFAULT 'optional',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (product_id, add_on_id),
    CONSTRAINT chk_product_add_ons_attachment CHECK (attachment IN ('mandatory', 'recommended', 'optional'))
);
CREATE INDEX idx_product_add_ons_add_on_id ON product_add_ons(add_on_id);
INSERT INTO product_add_ons (product_id, add_on_id, attachment)
SELECT product_id, id, 'optional' FROM add_ons;

-- The old policies read add_ons.product_id; they are replaced before the column goes.
DROP POLICY tenant_isolation ON add_ons;
DROP POLICY tenant_isolation ON subscription_add_ons;
ALTER TABLE add_ons DROP COLUMN product_id;
CREATE POLICY tenant_isolation ON add_ons
  USING (EXISTS (SELECT 1 FROM services sv WHERE sv.id = service_id AND sv.business_id = paylanggan_business_scope()))
  WITH CHECK (EXISTS (SELECT 1 FROM services sv WHERE sv.id = service_id AND sv.business_id = paylanggan_business_scope()));
CREATE POLICY tenant_isolation ON subscription_add_ons
  USING (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM add_ons a JOIN services sv ON sv.id=a.service_id WHERE a.id=add_on_id AND sv.business_id=paylanggan_business_scope()))
  WITH CHECK (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM add_ons a JOIN services sv ON sv.id=a.service_id WHERE a.id=add_on_id AND sv.business_id=paylanggan_business_scope()));

-- An attachment is valid only when product and add-on share one service of this business.
ALTER TABLE product_add_ons ENABLE ROW LEVEL SECURITY;
ALTER TABLE product_add_ons FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON product_add_ons
  USING (EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id=pr.service_id JOIN add_ons a ON a.service_id=sv.id WHERE pr.id=product_id AND a.id=add_on_id AND sv.business_id=paylanggan_business_scope()))
  WITH CHECK (EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id=pr.service_id JOIN add_ons a ON a.service_id=sv.id WHERE pr.id=product_id AND a.id=add_on_id AND sv.business_id=paylanggan_business_scope()));
CREATE POLICY worker_scope ON product_add_ons TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON product_add_ons FOR SELECT TO paylanggan_platform USING (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON product_add_ons TO paylanggan_tenant, paylanggan_worker;
GRANT SELECT ON product_add_ons TO paylanggan_platform;

ALTER TABLE products ADD COLUMN archived_at TIMESTAMPTZ;
ALTER TABLE plans ADD COLUMN archived_at TIMESTAMPTZ;
ALTER TABLE add_ons ADD COLUMN archived_at TIMESTAMPTZ;

-- +goose Down
-- Rolling back gives each add-on one product again. Refuse while that would
-- lose data: add-ons attached to no product are deleted (with their
-- subscription_add_ons), add-ons on several products keep only the first,
-- attachment kinds other than 'optional' and archive dates are dropped.
DO $$
DECLARE
    orphans BIGINT; shared BIGINT; kinds BIGINT; archived BIGINT;
BEGIN
    SELECT COUNT(*) INTO orphans FROM add_ons a WHERE NOT EXISTS (SELECT 1 FROM product_add_ons pa WHERE pa.add_on_id = a.id);
    SELECT COUNT(*) INTO shared FROM (SELECT add_on_id FROM product_add_ons GROUP BY add_on_id HAVING COUNT(*) > 1) s;
    SELECT COUNT(*) INTO kinds FROM product_add_ons WHERE attachment <> 'optional';
    SELECT (SELECT COUNT(*) FROM add_ons WHERE archived_at IS NOT NULL)
         + (SELECT COUNT(*) FROM plans WHERE archived_at IS NOT NULL)
         + (SELECT COUNT(*) FROM products WHERE archived_at IS NOT NULL) INTO archived;
    IF orphans + shared + kinds + archived > 0 THEN
        RAISE EXCEPTION 'Cannot roll back migration 59: % add-ons on no product would be deleted, % add-ons on several products, % non-optional attachments and % archived items would lose data',
            orphans, shared, kinds, archived;
    END IF;
END $$;
ALTER TABLE add_ons DROP COLUMN archived_at;
ALTER TABLE plans DROP COLUMN archived_at;
ALTER TABLE products DROP COLUMN archived_at;

-- Each add-on goes back to one product: the first one it was attached to.
-- Add-ons attached to no product cannot be represented and are removed.
ALTER TABLE add_ons ADD COLUMN product_id UUID REFERENCES products(id) ON DELETE CASCADE;
UPDATE add_ons a SET product_id = (
  SELECT pa.product_id FROM product_add_ons pa WHERE pa.add_on_id = a.id ORDER BY pa.created_at, pa.product_id LIMIT 1
);
DELETE FROM add_ons WHERE product_id IS NULL;
ALTER TABLE add_ons ALTER COLUMN product_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_add_ons_product_id ON add_ons(product_id);

DROP POLICY tenant_isolation ON subscription_add_ons;
DROP POLICY tenant_isolation ON add_ons;
DROP TABLE product_add_ons;
DROP INDEX idx_add_ons_service_id;
ALTER TABLE add_ons DROP COLUMN service_id;
CREATE POLICY tenant_isolation ON add_ons
  USING (EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id = pr.service_id WHERE pr.id = product_id AND sv.business_id = paylanggan_business_scope()))
  WITH CHECK (EXISTS (SELECT 1 FROM products pr JOIN services sv ON sv.id = pr.service_id WHERE pr.id = product_id AND sv.business_id = paylanggan_business_scope()));
CREATE POLICY tenant_isolation ON subscription_add_ons
  USING (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM add_ons a JOIN products pr ON pr.id=a.product_id JOIN services sv ON sv.id=pr.service_id WHERE a.id=add_on_id AND sv.business_id=paylanggan_business_scope()))
  WITH CHECK (EXISTS (SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=subscription_id AND c.business_id=paylanggan_business_scope()) AND EXISTS (SELECT 1 FROM add_ons a JOIN products pr ON pr.id=a.product_id JOIN services sv ON sv.id=pr.service_id WHERE a.id=add_on_id AND sv.business_id=paylanggan_business_scope()));
