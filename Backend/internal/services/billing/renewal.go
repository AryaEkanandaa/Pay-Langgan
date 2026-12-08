package billing

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
)

type RenewalService struct {
	db       *database.DB
	invoices *billingrepo.InvoiceRepository
}

func NewRenewalService(db *database.DB) *RenewalService {
	return &RenewalService{db: db, invoices: billingrepo.NewInvoiceRepository(db)}
}

type RenewalResult struct {
	InvoicesCreated int              `json:"invoices_created"`
	LegacySkipped   int              `json:"legacy_skipped"`
	Failures        []RenewalFailure `json:"failures"`
}
type RenewalFailure struct {
	SubscriptionID string `json:"subscription_id"`
	Error          string `json:"error"`
}

// Run issues at most limit periods, including missed periods, in independent
// transactions. Failed subscriptions are skipped for the remainder of this run.
func (s *RenewalService) Run(ctx context.Context, at time.Time, limit int) (RenewalResult, error) {
	result := RenewalResult{Failures: []RenewalFailure{}}
	if at.IsZero() || limit < 1 || limit > 10000 {
		return result, fmt.Errorf("time is required and limit must be 1..10000")
	}
	at = at.UTC()
	err := s.db.GetContext(ctx, &result.LegacySkipped, `SELECT count(*) FROM subscriptions
  WHERE status IN ('active','trial') AND next_billing_date <= $1 AND billing_anchor IS NULL`, at)
	if err != nil {
		return result, err
	}
	skipped := []string{}
	for attempt := 0; attempt < limit; attempt++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		id, found, err := s.renewOne(ctx, at, skipped)
		if err != nil {
			if id == "" {
				return result, err
			}
			skipped = append(skipped, id)
			result.Failures = append(result.Failures, RenewalFailure{id, err.Error()})
			continue
		}
		if !found {
			break
		}
		result.InvoicesCreated++
	}
	return result, nil
}

func (s *RenewalService) renewOne(ctx context.Context, at time.Time, skipped []string) (string, bool, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{})
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	// Suspended businesses get no new invoices; missed periods are issued
	// once the business is reactivated. A business whose PayLanggan account
	// is inactive gets none either; when it pays again only the current
	// period is issued (see the reactivated_at check below).
	query := `SELECT id, status, next_billing_date, billing_anchor, billing_cycle FROM subscriptions
  WHERE status IN ('active','trial') AND next_billing_date <= ? AND billing_anchor IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM customers c JOIN businesses b ON b.id = c.business_id
    WHERE c.id = subscriptions.customer_id AND b.status = 'suspended')
  AND NOT EXISTS (SELECT 1 FROM customers c JOIN platform_subscriptions ps ON ps.business_id = c.business_id
    WHERE c.id = subscriptions.customer_id AND ps.status = 'inactive')`
	args := []interface{}{at}
	if len(skipped) > 0 {
		query += ` AND id NOT IN (?)`
		args = append(args, skipped)
	}
	query += ` ORDER BY next_billing_date, id LIMIT 1 FOR UPDATE SKIP LOCKED`
	query, args, err = sqlx.In(query, args...)
	if err != nil {
		return "", false, err
	}
	var sub struct {
		Status string    `db:"status"`
		ID     string    `db:"id"`
		Start  time.Time `db:"next_billing_date"`
		Anchor time.Time `db:"billing_anchor"`
		Cycle  string    `db:"billing_cycle"`
	}
	err = tx.GetContext(ctx, &sub, tx.Rebind(query), args...)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var businessID string
	if err = tx.GetContext(ctx, &businessID, `SELECT c.business_id FROM subscriptions s JOIN customers c ON c.id = s.customer_id WHERE s.id = $1`, sub.ID); err != nil {
		return sub.ID, false, err
	}
	var reactivated sql.NullTime
	if err = tx.GetContext(ctx, &reactivated, `SELECT reactivated_at FROM platform_subscriptions WHERE business_id = $1`, businessID); err != nil && err != sql.ErrNoRows {
		return sub.ID, false, err
	}
	end, err := NextPeriod(sub.Anchor, sub.Start, sub.Cycle)
	if err != nil {
		return sub.ID, false, err
	}
	// Periods that ended while the business's PayLanggan account was
	// inactive are not billed: renewal resumes with the current period.
	missed := 0
	if reactivated.Valid && sub.Start.Before(reactivated.Time) {
		for !end.After(at) && missed < 1000 {
			sub.Start = end
			if end, err = NextPeriod(sub.Anchor, sub.Start, sub.Cycle); err != nil {
				return sub.ID, false, err
			}
			missed++
		}
	}
	invoice, err := IssueInvoiceContext(ctx, tx, s.invoices, sub.ID, sub.Start, end, sub.Cycle, false)
	if err != nil {
		return sub.ID, false, err
	}
	// Trial orders have no invoice at registration. Attach their first bill for order status/retries.
	if _, err = tx.ExecContext(ctx, `UPDATE merchant_orders SET invoice_id=$2 WHERE subscription_id=$1 AND invoice_id IS NULL`, sub.ID, invoice.ID); err != nil {
		return sub.ID, false, err
	}
	status := "active"
	if sub.Status == "trial" && invoice.Status != "paid" {
		status = "pending"
	}
	_, err = tx.ExecContext(ctx, `UPDATE subscriptions SET status = $3, next_billing_date = $2 WHERE id = $1`, sub.ID, end, status)
	if err != nil {
		return sub.ID, false, err
	}
	newValue := models.JSONMap{
		"invoice_id": invoice.ID, "period_start": sub.Start.Format(time.RFC3339Nano), "period_end": end.Format(time.RFC3339Nano)}
	if missed > 0 {
		newValue["skipped_periods"] = missed
	}
	entry := audit.Entry(businessID, "", "renew_subscription", "subscription", sub.ID, nil, newValue)
	if err = audit.Record(ctx, tx, entry); err != nil {
		return sub.ID, false, err
	}
	if err := tx.Commit(); err != nil {
		return sub.ID, false, err
	}
	return sub.ID, true, nil
}
