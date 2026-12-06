package models

import (
	"time"
)

type User struct {
	ID              string     `db:"id" json:"id"`
	BusinessID      *string    `db:"business_id" json:"business_id"`
	Name            string     `db:"name" json:"name"`
	Email           string     `db:"email" json:"email"`
	Password        string     `db:"password" json:"-"`
	Role            string     `db:"role" json:"role"`
	PasswordVersion int        `db:"password_version" json:"-"`
	DeactivatedAt   *time.Time `db:"deactivated_at" json:"deactivated_at"`
	// Super Admin TOTP (sealed by internal/secretvault); read only at login.
	TOTPSecret    []byte     `db:"totp_secret" json:"-"`
	TOTPEnabledAt *time.Time `db:"totp_enabled_at" json:"-"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at" json:"updated_at"`
}
