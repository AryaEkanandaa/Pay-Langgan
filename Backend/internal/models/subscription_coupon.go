package models

import (
	"time"
)

type SubscriptionCoupon struct {
	ID             string     `db:"id" json:"id"`
	SubscriptionID string     `db:"subscription_id" json:"subscription_id"`
	CouponID       string     `db:"coupon_id" json:"coupon_id"`
	AppliedAt      time.Time  `db:"applied_at" json:"applied_at"`
	ExpiredAt      *time.Time `db:"expired_at" json:"expired_at"`
	// Duration and DurationCycles are copied from the coupon when attached.
	// RemainingCycles counts the discounted invoices still left (nil = forever).
	Duration        string     `db:"duration" json:"duration"`
	DurationCycles  *int       `db:"duration_cycles" json:"duration_cycles"`
	RemainingCycles *int       `db:"remaining_cycles" json:"remaining_cycles"`
	LastPeriodStart *time.Time `db:"last_period_start" json:"-"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
}
