package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Approval states of a pricing request and of a coupon.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

// Entity types a pricing request can concern.
const (
	PricingEntityCoupon = "coupon"
	PricingEntityPlan   = "plan"
	PricingEntityAddOn  = "add_on"
	// PricingEntitySubscription is a cancellation by sales (kind cancel); it
	// shares the approval flow with price changes.
	PricingEntitySubscription = "subscription"
)

// Kinds of pricing request: a new coupon waiting to be usable, or new money
// values for an existing item.
const (
	PricingChangeCreate = "create"
	PricingChangeUpdate = "update"
	PricingChangeCancel = "cancel"
)

// SubscriptionCancel is Before and After of a cancellation request: the
// status when it was filed, and cancelled with the reason given by sales.
type SubscriptionCancel struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// SubscriptionCancellable reports whether a subscription with this status
// can still be cancelled.
func SubscriptionCancellable(status string) bool {
	switch status {
	case "pending", "trial", "active", "paused":
		return true
	}
	return false
}

// PricingChange is the stored change of a pricing request. Before and After
// hold the money fields of the item (PlanPricing, AddOnPricing or
// CouponPricing); Before is empty for a new coupon.
type PricingChange struct {
	Kind   string          `json:"kind"`
	Label  string          `json:"label"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after"`
}

func (c PricingChange) Value() (driver.Value, error) {
	return json.Marshal(c)
}

func (c *PricingChange) Scan(value interface{}) error {
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, c)
	case string:
		return json.Unmarshal([]byte(v), c)
	case nil:
		*c = PricingChange{}
		return nil
	}
	return errors.New("unsupported type for PricingChange")
}

// PricingApproval is a money change requested by sales and decided by an admin.
type PricingApproval struct {
	ID              string        `db:"id" json:"id"`
	BusinessID      string        `db:"business_id" json:"business_id"`
	EntityType      string        `db:"entity_type" json:"entity_type"`
	EntityID        *string       `db:"entity_id" json:"entity_id"`
	Change          PricingChange `db:"change" json:"change"`
	Status          string        `db:"status" json:"status"`
	RequestedBy     *string       `db:"requested_by" json:"requested_by"`
	RequestedByName *string       `db:"requested_by_name" json:"requested_by_name"`
	DecidedBy       *string       `db:"decided_by" json:"decided_by"`
	DecidedByName   *string       `db:"decided_by_name" json:"decided_by_name"`
	DecidedAt       *time.Time    `db:"decided_at" json:"decided_at"`
	CreatedAt       time.Time     `db:"created_at" json:"created_at"`
	// EntityName is the item's current name (coupon code for coupons), or
	// nil when the item was deleted after the request.
	EntityName *string `db:"entity_name" json:"entity_name"`
}

// PlanPricing are the fields of a plan that only an admin may change directly.
type PlanPricing struct {
	Price        float64 `db:"price" json:"price"`
	BillingCycle string  `db:"billing_cycle" json:"billing_cycle"`
	TrialDays    int     `db:"trial_days" json:"trial_days"`
}

// AddOnPricing are the fields of an add-on that only an admin may change directly.
type AddOnPricing struct {
	Price        float64 `db:"price" json:"price"`
	BillingCycle string  `db:"billing_cycle" json:"billing_cycle"`
}

// CouponPricing are the fields of a coupon that only an admin may change directly.
type CouponPricing struct {
	DiscountType   string     `db:"discount_type" json:"discount_type"`
	DiscountValue  float64    `db:"discount_value" json:"discount_value"`
	MaxUsage       *int       `db:"max_usage" json:"max_usage"`
	ExpiresAt      *time.Time `db:"expires_at" json:"expires_at"`
	Duration       string     `db:"duration" json:"duration"`
	DurationCycles *int       `db:"duration_cycles" json:"duration_cycles"`
}

// WithDurationOf fills a missing duration (a request filed before coupons had
// one) from cur, so old requests still compare and apply.
func (c CouponPricing) WithDurationOf(cur CouponPricing) CouponPricing {
	if c.Duration == "" {
		c.Duration, c.DurationCycles = cur.Duration, cur.DurationCycles
	}
	return c
}

// Equal reports whether both coupons give the same discount.
func (c CouponPricing) Equal(o CouponPricing) bool {
	if c.DiscountType != o.DiscountType || c.DiscountValue != o.DiscountValue {
		return false
	}
	if (c.MaxUsage == nil) != (o.MaxUsage == nil) || c.MaxUsage != nil && *c.MaxUsage != *o.MaxUsage {
		return false
	}
	if (c.ExpiresAt == nil) != (o.ExpiresAt == nil) || c.ExpiresAt != nil && !c.ExpiresAt.Equal(*o.ExpiresAt) {
		return false
	}
	if c.Duration != o.Duration || (c.DurationCycles == nil) != (o.DurationCycles == nil) || c.DurationCycles != nil && *c.DurationCycles != *o.DurationCycles {
		return false
	}
	return true
}

// PricingOf returns the money fields of a plan.
func (p *Plan) PricingOf() PlanPricing {
	return PlanPricing{Price: p.Price, BillingCycle: p.BillingCycle, TrialDays: p.TrialDays}
}

// PricingOf returns the money fields of an add-on.
func (a *AddOn) PricingOf() AddOnPricing {
	return AddOnPricing{Price: a.Price, BillingCycle: a.BillingCycle}
}

// PricingOf returns the money fields of a coupon.
func (c *Coupon) PricingOf() CouponPricing {
	return CouponPricing{DiscountType: c.DiscountType, DiscountValue: c.DiscountValue, MaxUsage: c.MaxUsage, ExpiresAt: c.ExpiresAt,
		Duration: c.Duration, DurationCycles: c.DurationCycles}
}

// CreatePricingApprovalRequest asks for new money values of an existing plan,
// add-on or coupon. After holds the full PlanPricing, AddOnPricing or
// CouponPricing.
type CreatePricingApprovalRequest struct {
	EntityType string          `json:"entity_type"`
	EntityID   string          `json:"entity_id"`
	After      json.RawMessage `json:"after"`
}
