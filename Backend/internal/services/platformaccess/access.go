// Package platformaccess decides, from a business's PayLanggan subscription
// status, what the business may still do. The worker moves a subscription to
// "inactive" once its grace period ends (see platformbilling); every check
// here reads that status, so the API, checkout and renewals agree.
package platformaccess

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// Subscription statuses of platform_subscriptions.
const (
	StatusPending   = "pending"
	StatusTrialing  = "trialing"
	StatusActive    = "active"
	StatusPastDue   = "past_due"
	StatusInactive  = "inactive"
	StatusCancelled = "cancelled"
)

// ErrorCode is the "error" field of a response refused because the business
// is inactive; the dashboard opens its payment prompt on it.
const ErrorCode = "platform_inactive"

// InactiveMessage is the text of that response.
const InactiveMessage = "Akun PayLanggan Anda tidak aktif, jadi data hanya bisa dilihat. Bayar langganan PayLanggan untuk mengaktifkannya lagi."

// ErrInactive is returned by services that refuse work for an inactive business.
var ErrInactive = errors.New(InactiveMessage)

// Status returns the subscription status of a business, or "" when it has
// no subscription row.
func Status(ctx context.Context, q sqlx.QueryerContext, businessID string) (string, error) {
	var status string
	err := sqlx.GetContext(ctx, q, &status, `SELECT status FROM platform_subscriptions WHERE business_id=$1`, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return status, err
}

// Writable reports whether the dashboard may change data. Only an inactive
// business is read-only.
func Writable(status string) bool { return status != StatusInactive }

// AcceptsOrders reports whether new customer orders and subscriptions may be
// created: during the trial, while paid, in the grace period, and until a
// cancelled subscription's paid period ends. A business without a
// subscription row never accepts orders.
func AcceptsOrders(status string) bool {
	switch status {
	case StatusTrialing, StatusActive, StatusPastDue, StatusCancelled:
		return true
	}
	return false
}
