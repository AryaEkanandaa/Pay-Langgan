package models

import "time"

type CreateCouponRequest struct {
	Code          string     `json:"code"`
	DiscountType  string     `json:"discount_type"`
	DiscountValue float64    `json:"discount_value"`
	MaxUsage      *int       `json:"max_usage"`
	ExpiresAt     *time.Time `json:"expires_at"`
	// Duration is once (default), repeating or forever; DurationCycles is
	// required for repeating only.
	Duration       string `json:"duration"`
	DurationCycles *int   `json:"duration_cycles"`
}

type UpdateCouponRequest struct {
	Code          string     `json:"code"`
	DiscountType  string     `json:"discount_type"`
	DiscountValue float64    `json:"discount_value"`
	MaxUsage      *int       `json:"max_usage"`
	ExpiresAt     *time.Time `json:"expires_at"`
	// Empty Duration keeps the current one. DurationCycles is used when the
	// result is repeating.
	Duration       string `json:"duration"`
	DurationCycles *int   `json:"duration_cycles"`
}
