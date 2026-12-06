package models

import (
	"errors"
	"time"
)

type Coupon struct {
	ID            string     `db:"id" json:"id"`
	BusinessID    string     `db:"business_id" json:"business_id"`
	Code          string     `db:"code" json:"code"`
	DiscountType  string     `db:"discount_type" json:"discount_type"`
	DiscountValue float64    `db:"discount_value" json:"discount_value"`
	MaxUsage      *int       `db:"max_usage" json:"max_usage"`
	UsedCount     int        `db:"used_count" json:"used_count"`
	ExpiresAt     *time.Time `db:"expires_at" json:"expires_at"`
	// Duration is how many invoices of a subscription carry the discount:
	// once (the first), repeating (DurationCycles invoices) or forever.
	Duration       string     `db:"duration" json:"duration"`
	DurationCycles *int       `db:"duration_cycles" json:"duration_cycles"`
	DeletedAt      *time.Time `db:"deleted_at" json:"-"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	// ApprovalStatus is pending for a coupon created by sales until an admin
	// approves it; only approved coupons can be used.
	ApprovalStatus string `db:"approval_status" json:"approval_status"`
	// PendingPricing reports an open request to change the discount.
	PendingPricing bool `db:"pending_pricing" json:"pending_pricing"`
}

// Coupon durations.
const (
	CouponOnce      = "once"
	CouponRepeating = "repeating"
	CouponForever   = "forever"
	// MaxCouponCycles is the most invoices a repeating coupon can discount.
	MaxCouponCycles = 120
)

// ValidCouponDuration reports whether duration and cycles go together:
// repeating needs 1..MaxCouponCycles cycles, once and forever none.
func ValidCouponDuration(duration string, cycles *int) bool {
	switch duration {
	case CouponOnce, CouponForever:
		return cycles == nil
	case CouponRepeating:
		return cycles != nil && *cycles >= 1 && *cycles <= MaxCouponCycles
	}
	return false
}

// ErrCouponUnusable means a coupon cannot be applied now. The errors Usable
// returns match it with errors.Is and keep their own message.
var ErrCouponUnusable = errors.New("coupon cannot be used")

type couponError string

func (e couponError) Error() string        { return string(e) }
func (e couponError) Is(target error) bool { return target == ErrCouponUnusable }

// Usable reports why the coupon cannot be applied now, or nil.
func (c *Coupon) Usable(now time.Time) error {
	if c.ApprovalStatus != ApprovalApproved {
		return couponError("coupon is waiting for admin approval")
	}
	if c.ExpiresAt != nil && c.ExpiresAt.Before(now) {
		return couponError("coupon has expired")
	}
	if c.MaxUsage != nil && c.UsedCount >= *c.MaxUsage {
		return couponError("coupon usage limit exceeded")
	}
	return nil
}

func (c *Coupon) IsValid() bool {
	if c.ApprovalStatus != ApprovalApproved {
		return false
	}
	if c.MaxUsage != nil && c.UsedCount >= *c.MaxUsage {
		return false
	}
	if c.ExpiresAt != nil && c.ExpiresAt.Before(time.Now()) {
		return false
	}
	return true
}
