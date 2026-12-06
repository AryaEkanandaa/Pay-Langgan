package models

import (
	"time"
)

type Customer struct {
	Status     string    `db:"status" json:"status,omitempty"`
	ID         string    `db:"id" json:"id"`
	BusinessID string    `db:"business_id" json:"business_id"`
	Name       string    `db:"name" json:"name"`
	Email      *string   `db:"email" json:"email"`
	Contact    *string   `db:"contact" json:"contact"`
	Meta       JSONMap   `db:"meta" json:"meta"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
	// ArchivedAt is set while the customer is archived: hidden from the list
	// and pickers, and no new subscriptions. History stays untouched.
	ArchivedAt *time.Time `db:"archived_at" json:"archived_at"`
}
