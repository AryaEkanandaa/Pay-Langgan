// Package pricing stores money changes requested by sales and applies them
// when an admin approves them.
package pricing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	subrepo "pay-langgan/internal/repositories/subscription"
)

var (
	// ErrPending means the item already has an open request.
	ErrPending = errors.New("masih ada permintaan perubahan harga yang menunggu persetujuan")
	// ErrDecided means the request was already approved or rejected.
	ErrDecided = errors.New("permintaan ini sudah diputuskan")
	// ErrEntityGone means the item of the request no longer exists.
	ErrEntityGone = errors.New("data pada permintaan ini sudah tidak ada")
	// ErrStale means the item's money values changed after the request.
	ErrStale = errors.New("permintaan ini sudah tidak sesuai dengan data terbaru")
	// ErrNotCancellable means the subscription of a cancellation request was
	// already cancelled (or can no longer be cancelled).
	ErrNotCancellable = errors.New("langganan ini sudah tidak bisa dibatalkan")
)

type ApprovalRepository struct {
	db *database.DB
}

func NewApprovalRepository(db *database.DB) *ApprovalRepository {
	return &ApprovalRepository{db: db}
}

const approvalColumns = `pa.id, pa.business_id, pa.entity_type, pa.entity_id, pa.change, pa.status,
	pa.requested_by, ru.name AS requested_by_name, pa.decided_by, du.name AS decided_by_name, pa.decided_at, pa.created_at,
	CASE pa.entity_type
		WHEN 'coupon' THEN (SELECT c.code FROM coupons c WHERE c.id = pa.entity_id AND c.business_id = pa.business_id AND c.deleted_at IS NULL)
		WHEN 'plan' THEN (SELECT pl.name FROM plans pl JOIN products p ON p.id = pl.product_id JOIN services s ON s.id = p.service_id
			WHERE pl.id = pa.entity_id AND s.business_id = pa.business_id)
		WHEN 'add_on' THEN (SELECT a.name FROM add_ons a JOIN services s ON s.id = a.service_id
			WHERE a.id = pa.entity_id AND s.business_id = pa.business_id)
		WHEN 'subscription' THEN (SELECT cu.name || ' · ' || pl.name FROM subscriptions sb
			JOIN customers cu ON cu.id = sb.customer_id JOIN plans pl ON pl.id = sb.plan_id
			WHERE sb.id = pa.entity_id AND cu.business_id = pa.business_id)
	END AS entity_name
	FROM pricing_approvals pa
	LEFT JOIN users ru ON ru.id = pa.requested_by
	LEFT JOIN users du ON du.id = pa.decided_by`

// Insert files a request with q, so it can share the transaction of the
// change that needs it. A second open request for the same item is ErrPending.
func Insert(q audit.Execer, a *models.PricingApproval) error {
	a.Status = models.ApprovalPending
	err := q.QueryRow(`INSERT INTO pricing_approvals (business_id, entity_type, entity_id, change, requested_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid) RETURNING id, created_at`,
		a.BusinessID, a.EntityType, a.EntityID, a.Change, deref(a.RequestedBy)).Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrPending
		}
		return fmt.Errorf("create pricing approval: %w", err)
	}
	return nil
}

// Request files a request and its audit entries in one transaction.
func (r *ApprovalRepository) Request(a *models.PricingApproval, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if err := Insert(q, a); err != nil {
			return "", err
		}
		return deref(a.EntityID), nil
	})
}

// List returns the business's requests, newest first. An empty status lists all.
func (r *ApprovalRepository) List(businessID, status string, page, limit int) ([]models.PricingApproval, int, error) {
	where := ` WHERE pa.business_id = $1`
	args := []interface{}{businessID}
	if status != "" {
		where += ` AND pa.status = $2`
		args = append(args, status)
	}
	var total int
	if err := r.db.Get(&total, `SELECT COUNT(*) FROM pricing_approvals pa`+where, args...); err != nil {
		return nil, 0, fmt.Errorf("count pricing approvals: %w", err)
	}
	query := `SELECT ` + approvalColumns + where +
		fmt.Sprintf(` ORDER BY pa.created_at DESC, pa.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, (page-1)*limit)
	list := []models.PricingApproval{}
	if err := r.db.Select(&list, query, args...); err != nil {
		return nil, 0, fmt.Errorf("find pricing approvals: %w", err)
	}
	return list, total, nil
}

// FindByID returns one request of the business, or nil.
func (r *ApprovalRepository) FindByID(id, businessID string) (*models.PricingApproval, error) {
	var a models.PricingApproval
	err := r.db.Get(&a, `SELECT `+approvalColumns+` WHERE pa.id = $1 AND pa.business_id = $2`, id, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find pricing approval: %w", err)
	}
	return &a, nil
}

// Decide approves or rejects a pending request. Approving applies the new
// values to the item in the same transaction, only if the item still has
// the values the request was made against (ErrStale otherwise), and records
// the decision in the activity log.
func (r *ApprovalRepository) Decide(ctx context.Context, id, businessID string, approve bool, deciderID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var a models.PricingApproval
	err = tx.GetContext(ctx, &a, `SELECT id, business_id, entity_type, entity_id, change, status, requested_by, decided_by, decided_at, created_at
		FROM pricing_approvals WHERE id = $1 AND business_id = $2 FOR UPDATE`, id, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	}
	if err != nil {
		return fmt.Errorf("lock pricing approval: %w", err)
	}
	if a.Status != models.ApprovalPending {
		return ErrDecided
	}

	status, action := models.ApprovalRejected, "reject_pricing_change"
	if a.EntityType == models.PricingEntitySubscription {
		action = "reject_subscription_cancel"
	}
	if approve {
		status, action = models.ApprovalApproved, "approve_pricing_change"
		if a.EntityType == models.PricingEntitySubscription {
			action = "approve_subscription_cancel"
			if err = cancelSubscription(ctx, tx, &a, deciderID); err != nil {
				return err
			}
		} else if err = apply(ctx, tx, &a); err != nil {
			return err
		}
	} else if a.Change.Kind == models.PricingChangeCreate && a.EntityID != nil {
		// A rejected new item stays unusable; it can only be deleted.
		if _, err = tx.ExecContext(ctx, `UPDATE `+tableOf[a.EntityType]+` SET approval_status = 'rejected'
			WHERE id = $1 AND approval_status = 'pending'`, *a.EntityID); err != nil {
			return fmt.Errorf("reject new %s: %w", a.EntityType, err)
		}
	}

	if _, err = tx.ExecContext(ctx, `UPDATE pricing_approvals SET status = $1, decided_by = NULLIF($2, '')::uuid, decided_at = NOW()
		WHERE id = $3`, status, deciderID, a.ID); err != nil {
		return fmt.Errorf("decide pricing approval: %w", err)
	}
	newValue := models.JSONMap{"approval_id": a.ID, "label": a.Change.Label, "kind": a.Change.Kind}
	if approve {
		newValue["after"] = rawMap(a.Change.After)
	}
	entry := audit.Entry(businessID, deciderID, action, a.EntityType, deref(a.EntityID), rawMap(a.Change.Before), newValue)
	if err = audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}

// apply writes the request's new values to its item, locked FOR UPDATE.
func apply(ctx context.Context, tx *sqlx.Tx, a *models.PricingApproval) error {
	if a.EntityID == nil {
		return ErrEntityGone
	}
	id := *a.EntityID
	switch a.EntityType {
	case models.PricingEntityPlan:
		var before, after models.PlanPricing
		var current struct {
			models.PlanPricing
			ApprovalStatus string `db:"approval_status"`
		}
		err := tx.GetContext(ctx, &current, `SELECT pl.price, pl.billing_cycle, pl.trial_days, pl.approval_status FROM plans pl
			JOIN products p ON p.id = pl.product_id JOIN services s ON s.id = p.service_id
			WHERE pl.id = $1 AND s.business_id = $2 FOR UPDATE OF pl`, id, a.BusinessID)
		if err = found(err); err != nil {
			return err
		}
		if a.Change.Kind == models.PricingChangeCreate {
			if err = json.Unmarshal(a.Change.After, &after); err != nil {
				return fmt.Errorf("decode pricing change: %w", err)
			}
			return approveNew(ctx, tx, "plans", id, current.ApprovalStatus, current.PlanPricing == after)
		}
		if err = decode(a.Change, &before, &after); err != nil {
			return err
		}
		if current.ApprovalStatus != models.ApprovalApproved || current.PlanPricing != before {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `UPDATE plans SET price = $1, billing_cycle = $2, trial_days = $3 WHERE id = $4`,
			after.Price, after.BillingCycle, after.TrialDays, id)
		return wrap(err, "apply plan price")
	case models.PricingEntityAddOn:
		var before, after models.AddOnPricing
		var current struct {
			models.AddOnPricing
			ApprovalStatus string `db:"approval_status"`
		}
		err := tx.GetContext(ctx, &current, `SELECT a.price, a.billing_cycle, a.approval_status FROM add_ons a
			JOIN services s ON s.id = a.service_id WHERE a.id = $1 AND s.business_id = $2 FOR UPDATE OF a`, id, a.BusinessID)
		if err = found(err); err != nil {
			return err
		}
		if a.Change.Kind == models.PricingChangeCreate {
			if err = json.Unmarshal(a.Change.After, &after); err != nil {
				return fmt.Errorf("decode pricing change: %w", err)
			}
			return approveNew(ctx, tx, "add_ons", id, current.ApprovalStatus, current.AddOnPricing == after)
		}
		if err = decode(a.Change, &before, &after); err != nil {
			return err
		}
		if current.ApprovalStatus != models.ApprovalApproved || current.AddOnPricing != before {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `UPDATE add_ons SET price = $1, billing_cycle = $2 WHERE id = $3`, after.Price, after.BillingCycle, id)
		return wrap(err, "apply add-on price")
	case models.PricingEntityCoupon:
		var row struct {
			models.CouponPricing
			ApprovalStatus string `db:"approval_status"`
		}
		err := tx.GetContext(ctx, &row, `SELECT discount_type, discount_value, max_usage, expires_at, duration, duration_cycles, approval_status
			FROM coupons WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL FOR UPDATE`, id, a.BusinessID)
		if err = found(err); err != nil {
			return err
		}
		var before, after models.CouponPricing
		if a.Change.Kind == models.PricingChangeCreate {
			// A new coupon is approved as stored; edits while it waited
			// refreshed the request, so a mismatch means a concurrent edit.
			if err = json.Unmarshal(a.Change.After, &after); err != nil {
				return fmt.Errorf("decode pricing change: %w", err)
			}
			return approveNew(ctx, tx, "coupons", id, row.ApprovalStatus, row.CouponPricing.Equal(after.WithDurationOf(row.CouponPricing)))
		}
		if err = decode(a.Change, &before, &after); err != nil {
			return err
		}
		// Requests filed before coupons had a duration keep the current one.
		before, after = before.WithDurationOf(row.CouponPricing), after.WithDurationOf(row.CouponPricing)
		if row.ApprovalStatus != models.ApprovalApproved || !row.CouponPricing.Equal(before) {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `UPDATE coupons SET discount_type = $1, discount_value = $2, max_usage = $3, expires_at = $4, duration = $5, duration_cycles = $6 WHERE id = $7`,
			after.DiscountType, after.DiscountValue, after.MaxUsage, after.ExpiresAt, after.Duration, after.DurationCycles, id)
		return wrap(err, "apply coupon discount")
	}
	return fmt.Errorf("unknown pricing entity %q", a.EntityType)
}

// cancelSubscription carries out an approved cancellation: the subscription
// ends now with the reason sales gave, as if the admin cancelled it.
func cancelSubscription(ctx context.Context, tx *sqlx.Tx, a *models.PricingApproval, deciderID string) error {
	if a.EntityID == nil {
		return ErrEntityGone
	}
	var sub struct {
		Status   string `db:"status"`
		Customer string `db:"customer"`
		Plan     string `db:"plan"`
	}
	err := tx.GetContext(ctx, &sub, `SELECT sb.status, cu.name AS customer, pl.name AS plan FROM subscriptions sb
		JOIN customers cu ON cu.id = sb.customer_id JOIN plans pl ON pl.id = sb.plan_id
		WHERE sb.id = $1 AND cu.business_id = $2 FOR UPDATE OF sb`, *a.EntityID, a.BusinessID)
	if err = found(err); err != nil {
		return err
	}
	if !models.SubscriptionCancellable(sub.Status) {
		return ErrNotCancellable
	}
	var after models.SubscriptionCancel
	if err = json.Unmarshal(a.Change.After, &after); err != nil {
		return fmt.Errorf("decode cancellation: %w", err)
	}
	voided, err := subrepo.VoidOpenInvoices(ctx, tx, *a.EntityID, sub.Status == "pending")
	if err != nil {
		return err
	}
	// end_date is a TIMESTAMP holding UTC, like the direct cancel.
	if _, err = tx.ExecContext(ctx, `UPDATE subscriptions SET status = 'cancelled', end_date = $1,
		meta = CASE WHEN $2 = '' THEN meta ELSE COALESCE(meta, '{}'::jsonb) || jsonb_build_object('cancel_reason', $2::text) END
		WHERE id = $3`, time.Now().UTC(), after.Reason, *a.EntityID); err != nil {
		return fmt.Errorf("cancel subscription: %w", err)
	}
	// The subscription's own history shows the cancellation too, written like
	// a direct cancel.
	label := models.JSONMap{"customer": sub.Customer, "plan": sub.Plan, "approval_id": a.ID}
	if len(voided) > 0 {
		label["cancelled_invoices"] = voided
	}
	return audit.Record(ctx, tx, audit.Entry(a.BusinessID, deciderID, "cancel_subscription", "subscription", *a.EntityID, nil, label))
}

// CloseCancelRequests marks open cancellation requests of a subscription as
// approved by actorID, for an admin who cancels it directly in tx.
func CloseCancelRequests(q audit.Execer, businessID, subscriptionID, actorID string) error {
	_, err := q.Exec(`UPDATE pricing_approvals SET status = 'approved', decided_by = NULLIF($1, '')::uuid, decided_at = NOW()
		WHERE business_id = $2 AND entity_type = 'subscription' AND entity_id = $3 AND status = 'pending'`, actorID, businessID, subscriptionID)
	return wrap(err, "close cancellation requests")
}

// HasPendingCancel reports whether a subscription has an open cancellation request.
func HasPendingCancel(q audit.Execer, businessID, subscriptionID string) (bool, error) {
	var pending bool
	err := q.Get(&pending, `SELECT EXISTS(SELECT 1 FROM pricing_approvals WHERE business_id = $1
		AND entity_type = 'subscription' AND entity_id = $2 AND status = 'pending')`, businessID, subscriptionID)
	if err != nil {
		return false, fmt.Errorf("find cancellation request: %w", err)
	}
	return pending, nil
}

// tableOf names the table of each entity type.
var tableOf = map[string]string{
	models.PricingEntityCoupon: "coupons",
	models.PricingEntityPlan:   "plans",
	models.PricingEntityAddOn:  "add_ons",
}

// approveNew makes a new item usable. It is approved as stored: edits made
// while it waited refreshed the request, so values that differ from the
// request (same) mean a concurrent edit.
func approveNew(ctx context.Context, tx *sqlx.Tx, table, id, status string, same bool) error {
	if status != models.ApprovalPending || !same {
		return ErrStale
	}
	_, err := tx.ExecContext(ctx, `UPDATE `+table+` SET approval_status = 'approved' WHERE id = $1`, id)
	return wrap(err, "approve new "+table)
}

func decode(change models.PricingChange, before, after interface{}) error {
	if len(change.Before) == 0 {
		return fmt.Errorf("decode pricing change: missing before")
	}
	if err := json.Unmarshal(change.Before, before); err != nil {
		return fmt.Errorf("decode pricing change: %w", err)
	}
	if err := json.Unmarshal(change.After, after); err != nil {
		return fmt.Errorf("decode pricing change: %w", err)
	}
	return nil
}

func found(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntityGone
	}
	if err != nil {
		return fmt.Errorf("lock pricing item: %w", err)
	}
	return nil
}

func wrap(err error, what string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func rawMap(raw json.RawMessage) models.JSONMap {
	if len(raw) == 0 {
		return nil
	}
	var m models.JSONMap
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isUniqueViolation(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "duplicate key value violates unique constraint") || strings.Contains(msg, "23505")
}
