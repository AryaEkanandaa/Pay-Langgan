-- +goose Up
-- One row per sign-in, so a user can sign out of one device without ending
-- the sessions on their other devices. The JWT carries the row's id ("sid");
-- every authenticated request checks that the row exists, belongs to the
-- token's user, is not revoked and has not expired. password_version still
-- ends every session at once (password reset, role change, deactivation).
--
-- Tokens issued before this migration carry no sid and are refused, so
-- everyone signs in again once.
--
-- On a database that already holds data, apply this with
-- Backend/.tmp/user-sessions-migration.

CREATE TABLE user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CHECK (expires_at > created_at)
);
CREATE INDEX idx_user_sessions_user_live ON user_sessions(user_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_user_sessions_expires ON user_sessions(expires_at, id);

ALTER TABLE user_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE user_sessions FORCE ROW LEVEL SECURITY;
-- Session checks for business users run on the tenant pool.
CREATE POLICY tenant_isolation ON user_sessions
 USING (EXISTS (SELECT 1 FROM users u WHERE u.id=user_id AND u.business_id=paylanggan_business_scope()))
 WITH CHECK (EXISTS (SELECT 1 FROM users u WHERE u.id=user_id AND u.business_id=paylanggan_business_scope()));
-- Sign-in, sign-up and sign-out run on the identity pool.
CREATE POLICY identity_scope ON user_sessions TO paylanggan_identity USING (true) WITH CHECK (true);
-- The retention job removes expired sessions (its batches lock rows with
-- FOR UPDATE, which needs UPDATE).
CREATE POLICY worker_scope ON user_sessions TO paylanggan_worker USING (true) WITH CHECK (true);
-- Session checks for the Super Admin run on the platform pool.
CREATE POLICY platform_read ON user_sessions FOR SELECT TO paylanggan_platform USING (true);

GRANT SELECT, INSERT, UPDATE ON user_sessions TO paylanggan_identity;
GRANT SELECT ON user_sessions TO paylanggan_tenant, paylanggan_platform;
GRANT SELECT, UPDATE, DELETE ON user_sessions TO paylanggan_worker;

-- +goose Down
DROP TABLE user_sessions;
