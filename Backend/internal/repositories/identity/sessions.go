package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"pay-langgan/internal/utils"
)

// SessionState is what VerifySession needs to accept a request.
type SessionState struct {
	// PasswordVersion is the user's current password version.
	PasswordVersion int
	// BusinessStatus is the status of the user's business ("" for a Super
	// Admin, who has none).
	BusinessStatus string
	// Live reports whether the token's user_sessions row exists for this
	// user, is not revoked and has not expired.
	Live bool
}

// CreateSession records one sign-in and returns its id, which the token
// carries as "sid".
func (r *AuthRepository) CreateSession(ctx context.Context, userID string, expiresAt time.Time) (string, error) {
	var id string
	err := r.db.GetContext(ctx, &id, `INSERT INTO user_sessions (user_id, expires_at) VALUES ($1, $2) RETURNING id`,
		userID, expiresAt.UTC())
	return id, err
}

// SessionState reads the state of the user and of the session sessionID,
// which must be a UUID. A deactivated user, or a user whose business was
// deleted, has no session: ErrUnauthorized, as Login refuses them.
func (r *AuthRepository) SessionState(ctx context.Context, userID, sessionID string) (SessionState, error) {
	var row struct {
		Version  int    `db:"password_version"`
		Status   string `db:"status"`
		Disabled bool   `db:"disabled"`
		Live     bool   `db:"live"`
	}
	err := r.db.GetContext(ctx, &row, `SELECT u.password_version, COALESCE(b.status, '') AS status,
		(u.deactivated_at IS NOT NULL OR (u.business_id IS NOT NULL AND (b.id IS NULL OR b.deleted))) AS disabled,
		EXISTS (SELECT 1 FROM user_sessions s WHERE s.id = $2 AND s.user_id = u.id
			AND s.revoked_at IS NULL AND s.expires_at > NOW()) AS live
		FROM users u LEFT JOIN businesses b ON b.id = u.business_id WHERE u.id=$1`, userID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionState{}, utils.ErrUnauthorized
	}
	if err != nil {
		return SessionState{}, err
	}
	if row.Disabled {
		return SessionState{}, utils.ErrUnauthorized
	}
	return SessionState{PasswordVersion: row.Version, BusinessStatus: row.Status, Live: row.Live}, nil
}

// RevokeSession ends one session of the user. Ending a session that is
// already ended is not an error.
func (r *AuthRepository) RevokeSession(ctx context.Context, userID, sessionID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, sessionID, userID)
	return err
}

// RevokeAllSessions ends every session of the user and returns how many
// were still open.
func (r *AuthRepository) RevokeAllSessions(ctx context.Context, userID string) (int64, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
