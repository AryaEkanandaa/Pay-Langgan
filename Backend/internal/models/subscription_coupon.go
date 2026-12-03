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
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
}
