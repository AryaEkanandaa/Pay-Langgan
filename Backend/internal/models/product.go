package models

import (
	"time"
)

type Product struct {
	ID                string     `db:"id" json:"id"`
	ServiceID         string     `db:"service_id" json:"service_id"`
	Name              string     `db:"name" json:"name"`
	Description       string     `db:"description" json:"description"`
	Status            string     `db:"status" json:"status"`
	Meta              JSONMap    `db:"meta" json:"meta"`
	ArchivedAt        *time.Time `db:"archived_at" json:"archived_at"`
	SubscriptionCount int        `db:"subscription_count" json:"subscription_count"`
	CreatedAt         time.Time  `db:"created_at" json:"created_at"`
}
