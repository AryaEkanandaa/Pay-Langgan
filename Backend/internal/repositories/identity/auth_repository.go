package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/ratelimit"
	"pay-langgan/internal/utils"
)

type AuthRepository struct {
	db *database.DB
}

func NewAuthRepository(db *database.DB) *AuthRepository {
	return &AuthRepository{db: db}
}

func (r *AuthRepository) FindUserByEmail(email string) (*models.User, error) {
	query := `SELECT id, business_id, name, email, password, role, created_at, updated_at, password_version, deactivated_at,
		totp_secret, totp_enabled_at
		FROM users WHERE email = $1`

	var user models.User
	err := r.db.Get(&user, query, email)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find user by email: %w", err)
	}
	return &user, nil
}

// FindUserByID reads a user with the TOTP columns, or nil when there is none.
func (r *AuthRepository) FindUserByID(ctx context.Context, id string) (*models.User, error) {
	var user models.User
	err := r.db.GetContext(ctx, &user, `SELECT id, business_id, name, email, password, role, created_at, updated_at, password_version, deactivated_at,
		totp_secret, totp_enabled_at
		FROM users WHERE id = $1`, id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	return &user, nil
}

// UseTOTPStep records the time step of a TOTP code used to sign in. It
// returns false when that step (or a later one) was used already: a code
// is accepted once.
func (r *AuthRepository) UseTOTPStep(ctx context.Context, userID string, step int64) (bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE users SET totp_last_step=$2
		WHERE id=$1 AND totp_enabled_at IS NOT NULL AND (totp_last_step IS NULL OR totp_last_step < $2)`, userID, step)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

// EnrollTOTP stores (or replaces) an active Super Admin's sealed TOTP secret.
// step is the step of the code that confirmed it, so that code cannot be
// used to sign in.
func (r *AuthRepository) EnrollTOTP(ctx context.Context, userID string, sealed []byte, step int64) error {
	result, err := r.db.ExecContext(ctx, `UPDATE users SET totp_secret=$2, totp_enabled_at=NOW(), totp_last_step=$3,
		updated_at=(NOW() AT TIME ZONE 'UTC')
		WHERE id=$1 AND role='super_admin' AND deactivated_at IS NULL`, userID, sealed, step)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return utils.ErrNotFound
	}
	return nil
}

func (r *AuthRepository) FindBusinessByID(id string) (*models.Business, error) {
	query := `SELECT id, name, status, deleted, created_at, updated_at, meta
		FROM businesses WHERE id = $1 AND deleted = FALSE`

	var business models.Business
	err := r.db.Get(&business, query, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find business by id: %w", err)
	}
	return &business, nil
}

func (r *AuthRepository) CreateBusinessAndUserTx(business *models.Business, user *models.User) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	bizQuery := `INSERT INTO businesses (name, status, deleted, created_at, updated_at, meta)
		VALUES ($1, 'active', FALSE, (NOW() AT TIME ZONE 'UTC'), (NOW() AT TIME ZONE 'UTC'), '{}'::jsonb)
		RETURNING id`

	err = tx.QueryRow(bizQuery, business.Name).Scan(&business.ID)
	if err != nil {
		return fmt.Errorf("insert business: %w", err)
	}

	userQuery := `INSERT INTO users (business_id, name, email, password, role, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'admin', (NOW() AT TIME ZONE 'UTC'), (NOW() AT TIME ZONE 'UTC'))
		RETURNING id`

	err = tx.QueryRow(userQuery, business.ID, user.Name, user.Email, user.Password).Scan(&user.ID)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}

	// Every new business starts on the default PayLanggan plan with a free
	// trial; the worker bills it when the trial ends.
	trialQuery := `INSERT INTO platform_subscriptions (business_id, status, plan_id, trial_ends_at, created_at, updated_at)
		SELECT $1, 'trialing', id, (NOW() AT TIME ZONE 'UTC') + make_interval(days => trial_days),
			(NOW() AT TIME ZONE 'UTC'), (NOW() AT TIME ZONE 'UTC')
		FROM platform_plans WHERE is_default`
	result, err := tx.Exec(trialQuery, business.ID)
	if err != nil {
		return fmt.Errorf("start platform trial: %w", err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("start platform trial: default plan missing")
	}

	return tx.Commit()
}

// AllowRequests counts one sign-in or sign-up attempt against each bucket.
func (r *AuthRepository) AllowRequests(ctx context.Context, buckets ...ratelimit.Bucket) (bool, error) {
	return ratelimit.AllowAll(ctx, r.db, buckets...)
}

// IsDuplicateEmail reports whether err is the unique violation raised when
// an e-mail address is already used by any account, in any business.
func IsDuplicateEmail(err error) bool {
	var pg *pq.Error
	return errors.As(err, &pg) && pg.Code == "23505" && pg.Table == "users"
}
