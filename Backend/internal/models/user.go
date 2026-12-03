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
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updated_at"`
}
