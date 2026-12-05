package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/utils"
)

// Errors returned by ChangeMember. Their text is shown to the admin as is.
var (
	ErrMemberSelf      = errors.New("Anda tidak dapat mengubah peran atau mencabut akses akun Anda sendiri.")
	ErrMemberLastAdmin = errors.New("Bisnis harus memiliki setidaknya satu admin aktif. Jadikan anggota lain admin terlebih dahulu.")
	ErrMemberInactive  = errors.New("Akses anggota ini sudah dicabut.")
	ErrMemberSameRole  = errors.New("Anggota ini sudah memiliki peran tersebut.")
	ErrActorNotAdmin   = errors.New("Hanya admin aktif yang dapat mengelola anggota tim.")
)

// MemberChange is either a new role or a revocation.
type MemberChange struct {
	Role       string
	Deactivate bool
}

// ChangeMember changes a team member's role or revokes their access in one
// transaction, together with its audit entry. Every active admin of the
// business is locked first, so two admins demoting each other at the same
// time cannot leave the business without an admin. The member's
// password_version is bumped, so tokens issued before the change (which carry
// the old role) are rejected on their next request.
func (r *UserRepository) ChangeMember(ctx context.Context, businessID, actorID, targetID string, change MemberChange) (*models.User, error) {
	if actorID == targetID {
		return nil, ErrMemberSelf
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var admins []string
	if err = tx.SelectContext(ctx, &admins, `SELECT id FROM users
		WHERE business_id=$1 AND role='admin' AND deactivated_at IS NULL
		ORDER BY id FOR UPDATE`, businessID); err != nil {
		return nil, fmt.Errorf("lock admins: %w", err)
	}

	var target models.User
	err = tx.GetContext(ctx, &target, `SELECT id, business_id, name, email, password, role, created_at, updated_at, deactivated_at
		FROM users WHERE id=$1 AND business_id=$2 FOR UPDATE`, targetID, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find member: %w", err)
	}
	if target.DeactivatedAt != nil {
		return nil, ErrMemberInactive
	}
	if !change.Deactivate && target.Role == change.Role {
		return nil, ErrMemberSameRole
	}
	losesAdmin := target.Role == string(models.RoleAdmin) && (change.Deactivate || change.Role != string(models.RoleAdmin))
	if losesAdmin && len(admins) <= 1 {
		return nil, ErrMemberLastAdmin
	}
	// The JWT role is checked by middleware; this also covers an admin whose
	// access changed while their request was in flight.
	actorIsAdmin := false
	for _, id := range admins {
		if id == actorID {
			actorIsAdmin = true
		}
	}
	if !actorIsAdmin {
		return nil, ErrActorNotAdmin
	}

	oldValue := models.JSONMap{"name": target.Name, "role": target.Role}
	newValue := models.JSONMap{"name": target.Name}
	action := "change_user_role"
	if change.Deactivate {
		action = "deactivate_user"
		err = tx.GetContext(ctx, &target.DeactivatedAt, `UPDATE users SET deactivated_at=NOW(), password_version=password_version+1, updated_at=(NOW() AT TIME ZONE 'UTC')
			WHERE id=$1 AND business_id=$2 RETURNING deactivated_at`, targetID, businessID)
		newValue["role"] = target.Role
		newValue["active"] = false
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE users SET role=$1, password_version=password_version+1, updated_at=(NOW() AT TIME ZONE 'UTC')
			WHERE id=$2 AND business_id=$3`, change.Role, targetID, businessID)
		target.Role = change.Role
		newValue["role"] = change.Role
	}
	if err != nil {
		return nil, fmt.Errorf("update member: %w", err)
	}
	if err = audit.Record(ctx, tx, audit.Entry(businessID, actorID, action, "user", targetID, oldValue, newValue)); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return &target, nil
}

type UserRepository struct {
	db *database.DB
}

func NewUserRepository(db *database.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) FindByEmail(email string) (*models.User, error) {
	query := `SELECT id, business_id, name, email, password, role, created_at, updated_at
		FROM users WHERE email = $1`
	var user models.User
	if err := r.db.Get(&user, query, email); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find user by email: %w", err)
	}
	return &user, nil
}

func (r *UserRepository) FindAllByBusinessID(businessID string) ([]models.User, error) {
	query := `SELECT id, business_id, name, email, password, role, created_at, updated_at, deactivated_at
		FROM users WHERE business_id = $1 ORDER BY deactivated_at IS NOT NULL, created_at, id`
	var users []models.User
	if err := r.db.Select(&users, query, businessID); err != nil {
		return nil, fmt.Errorf("find users by business: %w", err)
	}
	return users, nil
}

func (r *UserRepository) Create(user *models.User) error {
	query := `INSERT INTO users (business_id, name, email, password, role, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, (NOW() AT TIME ZONE 'UTC'), (NOW() AT TIME ZONE 'UTC'))
		RETURNING id, created_at, updated_at`
	if err := r.db.QueryRow(query, user.BusinessID, user.Name, user.Email, user.Password, user.Role).
		Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}
