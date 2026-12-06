package subscription

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/checkoutstate"

	"github.com/jmoiron/sqlx"
)

type SubscriptionRepository struct {
	db *database.DB
}

func NewSubscriptionRepository(db *database.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

func (r *SubscriptionRepository) FindAllByBusinessID(businessID string, page, limit int, status, search string) ([]models.Subscription, int, error) {
	baseWhere := "FROM subscriptions s JOIN customers c ON c.id = s.customer_id WHERE c.business_id = $1"
	args := []interface{}{businessID}
	argIdx := 2

	if status != "" {
		baseWhere += fmt.Sprintf(" AND s.status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}

	if search != "" {
		baseWhere += fmt.Sprintf(" AND (c.name ILIKE '%%%%' || $%d || '%%%%' OR COALESCE(c.email, '') ILIKE '%%%%' || $%d || '%%%%')", argIdx, argIdx+1)
		args = append(args, search, search)
		argIdx += 2
	}

	countQuery := "SELECT COUNT(*) " + baseWhere
	var total int
	err := r.db.Get(&total, countQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count subscriptions: %w", err)
	}

	offset := (page - 1) * limit
	checkoutStatus := "CASE WHEN s.status='pending' THEN " + checkoutstate.InvoiceSQL("(SELECT i.id FROM invoices i WHERE i.subscription_id=s.id ORDER BY i.created_at DESC, i.id DESC LIMIT 1)") + " ELSE '' END AS checkout_status, "
	withPlan := strings.Replace(baseWhere, " WHERE ", " LEFT JOIN plans pl ON pl.id = s.plan_id WHERE ", 1)
	dataQuery := fmt.Sprintf("SELECT %ss.id, s.customer_id, s.plan_id, s.status, s.start_date, s.billing_anchor, s.billing_cycle, s.next_billing_date, s.end_date, s.trial_ends_at, s.meta, s.created_at, c.name AS customer_name, COALESCE(pl.name, '') AS plan_name, pl.price AS plan_price, "+
		"EXISTS(SELECT 1 FROM pricing_approvals pa WHERE pa.business_id = c.business_id AND pa.entity_type = 'subscription' AND pa.entity_id = s.id AND pa.status = 'pending') AS pending_cancellation "+
		"%s ORDER BY s.created_at DESC, s.id DESC LIMIT $%d OFFSET $%d", checkoutStatus, withPlan, argIdx, argIdx+1)
	dataArgs := append(args, limit, offset)

	var subscriptions []models.Subscription
	err = r.db.Select(&subscriptions, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("find subscriptions: %w", err)
	}

	return subscriptions, total, nil
}

func (r *SubscriptionRepository) FindByIDAndBusinessID(id string, businessID string) (*models.Subscription, error) {
	query := `SELECT s.id, s.customer_id, s.plan_id, s.status, s.start_date, s.billing_anchor, s.billing_cycle, s.next_billing_date, s.end_date, s.trial_ends_at, s.meta, s.created_at
		FROM subscriptions s
		JOIN customers c ON c.id = s.customer_id
		WHERE s.id = $1 AND c.business_id = $2`
	var sub models.Subscription
	err := r.db.Get(&sub, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find subscription by id: %w", err)
	}
	return &sub, nil
}

func (r *SubscriptionRepository) FindByID(id string) (*models.Subscription, error) {
	query := `SELECT id, customer_id, plan_id, status, start_date, billing_anchor, billing_cycle, next_billing_date, end_date, trial_ends_at, meta, created_at
		FROM subscriptions WHERE id = $1`
	var sub models.Subscription
	err := r.db.Get(&sub, query, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find subscription by id: %w", err)
	}
	return &sub, nil
}

func (r *SubscriptionRepository) Create(tx *sqlx.Tx, sub *models.Subscription) error {
	if sub.Meta == nil {
		sub.Meta = make(models.JSONMap)
	}
	query := `INSERT INTO subscriptions (customer_id, plan_id, status, start_date, billing_anchor, billing_cycle, next_billing_date, end_date, trial_ends_at, meta, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, (NOW() AT TIME ZONE 'UTC'))
		RETURNING id, created_at`
	err := tx.QueryRow(query, sub.CustomerID, sub.PlanID, sub.Status, sub.StartDate, sub.BillingAnchor, sub.BillingCycle, sub.NextBillingDate, sub.EndDate, sub.TrialEndsAt, sub.Meta).
		Scan(&sub.ID, &sub.CreatedAt)
	if err != nil {
		return fmt.Errorf("create subscription: %w", err)
	}
	return nil
}

func (r *SubscriptionRepository) UpdateStatus(tx *sqlx.Tx, sub *models.Subscription) error {
	if sub.Meta == nil {
		sub.Meta = make(models.JSONMap)
	}
	query := `UPDATE subscriptions SET status = $1, end_date = $2, next_billing_date = $3, trial_ends_at = $4, meta = $5, billing_anchor = $7
		WHERE id = $6`
	_, err := tx.Exec(query, sub.Status, sub.EndDate, sub.NextBillingDate, sub.TrialEndsAt, sub.Meta, sub.ID, sub.BillingAnchor)
	if err != nil {
		return fmt.Errorf("update subscription status: %w", err)
	}
	return nil
}

func timePtr(t time.Time) *time.Time {
	return &t
}

func (r *SubscriptionRepository) LockByIDAndBusinessID(tx *sqlx.Tx, id string, businessID string) (*models.Subscription, error) {
	var sub models.Subscription
	err := tx.Get(&sub, `SELECT s.* FROM subscriptions s JOIN customers c ON c.id = s.customer_id
  WHERE s.id = $1 AND c.business_id = $2 FOR UPDATE OF s`, id, businessID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sub, nil
}
