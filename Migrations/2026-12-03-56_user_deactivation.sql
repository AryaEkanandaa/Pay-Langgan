-- +goose Up
-- An admin can revoke a team member's access. The row stays so audit logs and
-- other records keep pointing at the person who did the work. Revoking also
-- bumps password_version, so JWTs issued before it are rejected on the next
-- request (see AuthService.VerifySession).
ALTER TABLE users ADD COLUMN deactivated_at TIMESTAMPTZ;

-- The last-admin check counts active admins of one business.
CREATE INDEX IF NOT EXISTS idx_users_business_active_role
    ON users(business_id, role) WHERE deactivated_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_users_business_active_role;
ALTER TABLE users DROP COLUMN IF EXISTS deactivated_at;
