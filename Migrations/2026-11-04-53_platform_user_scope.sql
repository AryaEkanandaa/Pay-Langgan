-- +goose Up
-- The platform dashboard verifies the Super Admin session only. It does not
-- need to inspect tenant user IDs or password versions.
DROP POLICY platform_read ON users;
CREATE POLICY platform_read ON users FOR SELECT TO paylanggan_platform
 USING (business_id IS NULL);

-- +goose Down
DROP POLICY platform_read ON users;
CREATE POLICY platform_read ON users FOR SELECT TO paylanggan_platform
 USING (true);
