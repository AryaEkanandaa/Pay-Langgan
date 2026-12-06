package models

import (
	"time"
)

type Subscription struct {
	CheckoutStatus  string     `db:"checkout_status" json:"checkout_status,omitempty"`
	BillingAnchor   *time.Time `db:"billing_anchor" json:"billing_anchor"`
	BillingCycle    *string    `db:"billing_cycle" json:"billing_cycle"`
	ID              string     `db:"id" json:"id"`
	CustomerID      string     `db:"customer_id" json:"customer_id"`
	PlanID          string     `db:"plan_id" json:"plan_id"`
	Status          string     `db:"status" json:"status"`
	StartDate       time.Time  `db:"start_date" json:"start_date"`
	NextBillingDate *time.Time `db:"next_billing_date" json:"next_billing_date"`
	EndDate         *time.Time `db:"end_date" json:"end_date"`
	TrialEndsAt     *time.Time `db:"trial_ends_at" json:"trial_ends_at"`
	Meta            JSONMap    `db:"meta" json:"meta"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	// Filled by the list query so the dashboard can show names without
	// loading every customer and plan.
	CustomerName string   `db:"customer_name" json:"customer_name,omitempty"`
	PlanName     string   `db:"plan_name" json:"plan_name,omitempty"`
	PlanPrice    *float64 `db:"plan_price" json:"plan_price,omitempty"`
	// PendingCancellation reports a cancellation by sales waiting for an
	// admin (list query only).
	PendingCancellation bool `db:"pending_cancellation" json:"pending_cancellation,omitempty"`
}

type SubscriptionAddOn struct {
	ID             string    `db:"id" json:"id"`
	SubscriptionID string    `db:"subscription_id" json:"subscription_id"`
	AddOnID        string    `db:"add_on_id" json:"add_on_id"`
	Quantity       int       `db:"quantity" json:"quantity"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
}
