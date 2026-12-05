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
)

type AuthRepository struct {
	db *database.DB
}

func NewAuthRepository(db *database.DB) *AuthRepository {
	return &AuthRepository{db: db}
}

func (r *AuthRepository) FindUserByEmail(email string) (*models.User, error) {
	query := `SELECT id, business_id, name, email, password, role, created_at, updated_at, password_version, deactivated_at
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
