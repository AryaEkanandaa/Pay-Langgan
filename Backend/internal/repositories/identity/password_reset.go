package identity

import (
	"context"
	"database/sql"
	"errors"

	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/utils"
)

type PasswordResetJob struct {
	ID        string `db:"id"`
	UserID    string `db:"user_id"`
	Recipient string `db:"recipient"`
	Nonce     []byte `db:"nonce"`
	TokenHash []byte `db:"token_hash"`
	Attempts  int    `db:"attempts"`
}

func (r *AuthRepository) QueuePasswordReset(ctx context.Context, email string, hash, nonce []byte) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	err = tx.GetContext(ctx, &id, `SELECT id FROM users WHERE lower(email)=$1 AND deactivated_at IS NULL FOR UPDATE`, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var recent int
	if err = tx.GetContext(ctx, &recent, `SELECT count(*) FROM password_reset_requests WHERE user_id=$1 AND created_at>NOW()-INTERVAL '1 hour'`, id); err != nil {
		return err
	}
	var cooldown bool
	if err = tx.GetContext(ctx, &cooldown, `SELECT EXISTS(SELECT 1 FROM password_reset_requests WHERE user_id=$1 AND created_at>NOW()-INTERVAL '1 minute')`, id); err != nil {
		return err
	}
	if cooldown || recent >= 5 {
		return nil
	}
	// Issuing another link does not revoke older links until a password is changed.
	_, err = tx.ExecContext(ctx, `INSERT INTO password_reset_requests(user_id,recipient,token_hash,nonce) VALUES($1,$2,$3,$4)`, id, email, hash, nonce)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *AuthRepository) ConsumePasswordReset(ctx context.Context, hash []byte, password string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userID string
	// Lock the user first so two different links for the same account cannot both succeed.
	err = tx.GetContext(ctx, &userID, `SELECT u.id FROM users u JOIN password_reset_requests p ON p.user_id=u.id WHERE p.token_hash=$1 AND p.recipient=lower(u.email) FOR UPDATE OF u`, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return utils.ErrBadRequest
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE password_reset_requests SET used_at=NOW(),nonce=NULL WHERE token_hash=$1 AND user_id=$2 AND used_at IS NULL AND expires_at>NOW()`, hash, userID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return utils.ErrBadRequest
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET password=$1,password_version=password_version+1,updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$2`, password, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE password_reset_requests SET used_at=COALESCE(used_at,NOW()),nonce=NULL,status=CASE WHEN status IN ('queued','sending') THEN 'cancelled' ELSE status END WHERE user_id=$1`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// SessionState returns the user's password version and the status of the
// user's business ("" for a Super Admin, who has none). A deactivated user,
// or a user whose business was deleted, has no session: ErrUnauthorized, as
// Login refuses them.
func (r *AuthRepository) SessionState(ctx context.Context, userID string) (int, string, error) {
	var row struct {
		Version  int    `db:"password_version"`
		Status   string `db:"status"`
		Disabled bool   `db:"disabled"`
	}
	err := r.db.GetContext(ctx, &row, `SELECT u.password_version, COALESCE(b.status, '') AS status,
		(u.deactivated_at IS NOT NULL OR (u.business_id IS NOT NULL AND (b.id IS NULL OR b.deleted))) AS disabled
		FROM users u LEFT JOIN businesses b ON b.id = u.business_id WHERE u.id=$1`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", utils.ErrUnauthorized
	}
	if err != nil {
		return 0, "", err
	}
	if row.Disabled {
		return 0, "", utils.ErrUnauthorized
	}
	return row.Version, row.Status, nil
}

// ClaimPasswordReset reserves the oldest due reset email, or returns nil.
func (r *AuthRepository) ClaimPasswordReset(ctx context.Context) (*PasswordResetJob, error) {
	job := &PasswordResetJob{}
	ok, err := delivery.Claim(ctx, r.db, delivery.PasswordResets, "id,user_id,recipient,nonce,token_hash,attempts", job)
	if err != nil || !ok {
		return nil, err
	}
	return job, nil
}

// FinishPasswordReset records a sent or previewed reset email.
func (r *AuthRepository) FinishPasswordReset(ctx context.Context, job *PasswordResetJob, status string) error {
	return delivery.Finish(ctx, r.db, delivery.PasswordResets, job.ID, job.Attempts, status)
}

// RetryPasswordReset records a failed attempt (retried or final).
func (r *AuthRepository) RetryPasswordReset(ctx context.Context, job *PasswordResetJob, cause error) error {
	_, err := delivery.Retry(ctx, r.db, delivery.PasswordResets, job.ID, job.Attempts, cause)
	return err
}

// CancelPasswordReset ends a reset email that must not be sent.
func (r *AuthRepository) CancelPasswordReset(ctx context.Context, job *PasswordResetJob, code string) error {
	return delivery.Cancel(ctx, r.db, delivery.PasswordResets, job.ID, job.Attempts, code)
}

// ReleasePasswordReset gives a claimed job back when the worker stops.
func (r *AuthRepository) ReleasePasswordReset(ctx context.Context, job *PasswordResetJob) error {
	return delivery.Release(ctx, r.db, delivery.PasswordResets, job.ID, job.Attempts)
}

// RecipientSuppressed reports whether reset emails to this address bounce.
func (r *AuthRepository) RecipientSuppressed(ctx context.Context, recipient string) (bool, error) {
	return delivery.Suppressed(ctx, r.db, recipient)
}

// CleanPasswordResets ends expired or used links and keeps short-lived
// recovery material out of long-term queue history.
func (r *AuthRepository) CleanPasswordResets(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE password_reset_requests SET status='cancelled',nonce=NULL,last_error='link_not_applicable' WHERE status IN ('queued','sending') AND used_at IS NOT NULL AND next_attempt_at<=NOW()`); err != nil {
		return err
	}
	if err := delivery.Expire(ctx, r.db, delivery.PasswordResets, "cancelled"); err != nil {
		return err
	}
	if err := delivery.Sweep(ctx, r.db, delivery.PasswordResets); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM password_reset_requests WHERE created_at<NOW()-INTERVAL '1 day'`)
	return err
}
