package models

import (
	"time"
)

type Plan struct {
	ID                string     `db:"id" json:"id"`
	PublicID          string     `db:"public_id" json:"public_id"`
	ProductID         string     `db:"product_id" json:"product_id"`
	Name              string     `db:"name" json:"name"`
	Price             float64    `db:"price" json:"price"`
	BillingCycle      string     `db:"billing_cycle" json:"billing_cycle"`
	TrialDays         int        `db:"trial_days" json:"trial_days"`
	Meta              JSONMap    `db:"meta" json:"meta"`
	ArchivedAt        *time.Time `db:"archived_at" json:"archived_at"`
	SubscriptionCount int        `db:"subscription_count" json:"subscription_count"`
	// ApprovalStatus is pending for an item created by sales until an admin
	// approves it; only approved items can be sold.
	ApprovalStatus string `db:"approval_status" json:"approval_status"`
	// PendingPricing reports an open request to change the price.
	PendingPricing bool      `db:"pending_pricing" json:"pending_pricing"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
}
