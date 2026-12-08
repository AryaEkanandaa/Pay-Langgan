package platformbilling

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	billing "pay-langgan/internal/services/billing"
)

// graceEnd is when an unpaid subscription whose period (or trial) ended at
// due becomes inactive.
func graceEnd(due time.Time) time.Time { return due.AddDate(0, 0, GraceDays) }

// recordTrialStartOne writes the "trial started" entry of one trialing
// business that has none yet. Signup runs on the identity pool, which cannot
// write the business activity log, so the worker records it shortly after.
func (s *Service) recordTrialStartOne(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var row struct {
		BusinessID string    `db:"business_id"`
		TrialEnds  time.Time `db:"trial_ends_at"`
		PlanID     string    `db:"plan_id"`
	}
	err = tx.GetContext(ctx, &row, `SELECT s.business_id,s.trial_ends_at,s.plan_id FROM platform_subscriptions s
 WHERE s.status='trialing' AND NOT EXISTS (SELECT 1 FROM audit_logs a WHERE a.business_id=s.business_id AND a.action='platform_trial_started')
 ORDER BY s.created_at, s.business_id LIMIT 1 FOR UPDATE OF s SKIP LOCKED`)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = audit.Record(ctx, tx, audit.Entry(row.BusinessID, "", "platform_trial_started", "platform_subscription", "",
		nil, models.JSONMap{"status": "trialing", "plan_id": row.PlanID, "trial_ends_at": row.TrialEnds.UTC().Format(time.RFC3339)})); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// graceColumn is a past_due subscription's grace end. Rows that went past
// due before migration 79 (or were written without it) count from paid_through.
const graceColumn = `COALESCE(grace_ends_at, COALESCE(paid_through, updated_at) + INTERVAL '8 days')`
const prefixedGrace = `COALESCE(s.grace_ends_at, COALESCE(s.paid_through, s.updated_at) + INTERVAL '8 days')`

// applyScheduledPrices makes scheduled prices current once their date has
// come. Invoices already use PriceAt, so this only tidies the plan.
func (s *Service) applyScheduledPrices(ctx context.Context) (int, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE platform_plans SET monthly_price=pending_price,pending_price=NULL,
 pending_price_effective_at=NULL,updated_at=NOW() WHERE pending_price_effective_at <= NOW()`)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	return int(n), err
}

// endTrialOne bills one business whose trial is over: the first month's
// invoice is issued and the grace period starts.
func (s *Service) endTrialOne(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var row struct {
		BusinessID string    `db:"business_id"`
		TrialEnds  time.Time `db:"trial_ends_at"`
	}
	err = tx.GetContext(ctx, &row, `SELECT business_id,trial_ends_at FROM platform_subscriptions
 WHERE status='trialing' AND trial_ends_at <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY trial_ends_at,business_id LIMIT 1 FOR UPDATE SKIP LOCKED`)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	plan, err := SubscriptionPlan(ctx, tx, row.BusinessID)
	if err != nil {
		return false, err
	}
	start := row.TrialEnds.UTC()
	end, err := billing.NextPeriod(start, start, "monthly")
	if err != nil {
		return false, err
	}
	// An admin who opened checkout during the trial already has this
	// invoice (same period start); it is kept.
	if _, err = tx.ExecContext(ctx, `INSERT INTO platform_invoices(business_id,plan_id,period_start,period_end,amount,due_date)
 VALUES($1,$2,$3,$4,$5,$3) ON CONFLICT(business_id,period_start) DO NOTHING`, row.BusinessID, plan.ID, start, end, plan.PriceAt(start)); err != nil {
		return false, err
	}
	grace := graceEnd(start)
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='past_due',next_billing_date=$2,grace_ends_at=$3,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id=$1`, row.BusinessID, end, grace); err != nil {
		return false, err
	}
	if err = audit.Record(ctx, tx, audit.Entry(row.BusinessID, "", "platform_trial_ended", "platform_subscription", "",
		models.JSONMap{"status": "trialing", "trial_ends_at": start.Format(time.RFC3339)},
		models.JSONMap{"status": "past_due", "grace_ends_at": grace.Format(time.RFC3339), "amount": plan.PriceAt(start)})); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// deactivateOne makes one business inactive after its grace period: its
// unpaid PayLanggan invoices are voided (a new period starts when it pays)
// and the admins are told.
func (s *Service) deactivateOne(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var row struct {
		BusinessID string    `db:"business_id"`
		GraceEnds  time.Time `db:"grace_ends_at"`
	}
	err = tx.GetContext(ctx, &row, `SELECT business_id,`+graceColumn+` AS grace_ends_at FROM platform_subscriptions
 WHERE status='past_due' AND `+graceColumn+` <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY 2,business_id LIMIT 1 FOR UPDATE SKIP LOCKED`)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='inactive',inactive_at=$2,updated_at=$2
 WHERE business_id=$1`, row.BusinessID, now); err != nil {
		return false, err
	}
	var voided []struct {
		ID     string `db:"id"`
		Amount int64  `db:"amount"`
	}
	if err = tx.SelectContext(ctx, &voided, `UPDATE platform_invoices SET status='void',voided_at=$2
 WHERE business_id=$1 AND status='pending' RETURNING id,amount`, row.BusinessID, now); err != nil {
		return false, err
	}
	// Checkout sessions of voided invoices cannot be paid any more. A session
	// still "creating" is left to the stuck-session sweep.
	if _, err = tx.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='expired',updated_at=$2
 WHERE status='active' AND invoice_id IN (SELECT id FROM platform_invoices WHERE business_id=$1 AND status='void')`, row.BusinessID, now); err != nil {
		return false, err
	}
	entries := []models.AuditLog{audit.Entry(row.BusinessID, "", "platform_account_inactive", "platform_subscription", "",
		models.JSONMap{"status": "past_due", "grace_ends_at": row.GraceEnds.Format(time.RFC3339)},
		models.JSONMap{"status": "inactive", "inactive_at": now.Format(time.RFC3339)})}
	for _, invoice := range voided {
		entries = append(entries, audit.Entry(row.BusinessID, "", "void_platform_invoice", "platform_invoice", invoice.ID,
			models.JSONMap{"status": "pending", "amount": invoice.Amount}, models.JSONMap{"status": "void"}))
	}
	for _, entry := range entries {
		if err = audit.Record(ctx, tx, entry); err != nil {
			return false, err
		}
	}
	if _, err = queueNotice(ctx, tx, row.BusinessID, "inactive", "inactive:"+row.BusinessID+":"+now.Format(time.RFC3339),
		inactiveNotice()); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// queueReminders queues the reminder emails that are due at now. Each one is
// keyed so it is queued once, however often the worker runs.
func (s *Service) queueReminders(ctx context.Context, now time.Time) (int, error) {
	total := 0
	// H-3: the trial ends in three days.
	var trials []struct {
		BusinessID string    `db:"business_id"`
		Ends       time.Time `db:"trial_ends_at"`
	}
	if err := s.db.SelectContext(ctx, &trials, `SELECT business_id,trial_ends_at FROM platform_subscriptions
 WHERE status='trialing' AND trial_ends_at > $1 AND trial_ends_at <= $1 + INTERVAL '3 days'`, now); err != nil {
		return total, err
	}
	for _, row := range trials {
		plan, err := SubscriptionPlan(ctx, s.db, row.BusinessID)
		if err != nil {
			return total, err
		}
		n, err := queueNotice(ctx, s.db, row.BusinessID, "trial_ending", "trial_ending:"+row.BusinessID+":"+row.Ends.Format(time.RFC3339),
			trialEndingNotice(row.Ends, plan.PriceAt(row.Ends)))
		if err != nil {
			return total, err
		}
		total += n
	}
	// H-3: a paid period without auto-debit ends in three days.
	var due []struct {
		BusinessID  string    `db:"business_id"`
		PaidThrough time.Time `db:"paid_through"`
	}
	if err := s.db.SelectContext(ctx, &due, `SELECT business_id,paid_through FROM platform_subscriptions
 WHERE status IN ('active','cancelled') AND paid_through > $1 AND paid_through <= $1 + INTERVAL '3 days'
 AND NOT (auto_renew_revoked_at IS NULL AND auto_renew_consent_at IS NOT NULL AND payment_token_id IS NOT NULL
   AND auto_renew_consent_expires_at > $1)`, now); err != nil {
		return total, err
	}
	for _, row := range due {
		plan, err := SubscriptionPlan(ctx, s.db, row.BusinessID)
		if err != nil {
			return total, err
		}
		n, err := queueNotice(ctx, s.db, row.BusinessID, "invoice_due", "due_soon:"+row.BusinessID+":"+row.PaidThrough.Format(time.RFC3339),
			dueSoonNotice(row.PaidThrough, plan.PriceAt(row.PaidThrough)))
		if err != nil {
			return total, err
		}
		total += n
	}
	// Day 0: an invoice waits for manual payment, because there is no
	// auto-debit for it or the debit failed.
	var invoices []struct {
		BusinessID string    `db:"business_id"`
		InvoiceID  string    `db:"id"`
		Amount     int64     `db:"amount"`
		GraceEnds  time.Time `db:"grace_ends_at"`
	}
	if err := s.db.SelectContext(ctx, &invoices, `SELECT i.business_id,i.id,i.amount,`+prefixedGrace+` AS grace_ends_at
 FROM platform_invoices i JOIN platform_subscriptions s ON s.business_id=i.business_id
 WHERE i.status='pending' AND s.status='past_due' AND i.due_date <= $1
 AND (EXISTS (SELECT 1 FROM platform_autopay_charges ac WHERE ac.invoice_id=i.id AND ac.status IN ('failed','review_required'))
   OR NOT (s.payment_token_id IS NOT NULL AND s.auto_renew_consent_at IS NOT NULL AND s.auto_renew_revoked_at IS NULL
     AND s.auto_renew_consent_expires_at > $1 AND i.period_start >= s.auto_renew_consent_at
     AND i.amount <= COALESCE(s.consented_amount,0)))`, now); err != nil {
		return total, err
	}
	for _, row := range invoices {
		n, err := queueNotice(ctx, s.db, row.BusinessID, "invoice_due", "invoice_due:"+row.InvoiceID, invoiceDueNotice(row.Amount, row.GraceEnds))
		if err != nil {
			return total, err
		}
		total += n
	}
	// Day 5 (three days before) and day 7 (the day before) of the grace period;
	// the account becomes inactive on day 8.
	var grace []struct {
		BusinessID string    `db:"business_id"`
		Ends       time.Time `db:"grace_ends_at"`
	}
	if err := s.db.SelectContext(ctx, &grace, `SELECT business_id,`+graceColumn+` AS grace_ends_at FROM platform_subscriptions
 WHERE status='past_due' AND `+graceColumn+` > $1 AND `+graceColumn+` <= $1 + INTERVAL '3 days'`, now); err != nil {
		return total, err
	}
	for _, row := range grace {
		kind := "inactive_soon"
		if !row.Ends.After(now.Add(24 * time.Hour)) {
			kind = "inactive_tomorrow"
		}
		n, err := queueNotice(ctx, s.db, row.BusinessID, kind, kind+":"+row.BusinessID+":"+row.Ends.Format(time.RFC3339), graceNotice(kind, row.Ends))
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// queueNotice queues one email per active admin of the business. key makes
// it idempotent; it returns how many emails were queued now.
func queueNotice(ctx context.Context, q sqlx.ExtContext, businessID, kind, key string, notice Notice) (int, error) {
	result, err := q.ExecContext(ctx, `INSERT INTO platform_email_deliveries(business_id,kind,dedupe_key,recipient,props)
 SELECT $1,$2,$3||':'||u.id,lower(u.email),$4 FROM users u
 WHERE u.business_id=$1 AND u.role='admin' AND u.deactivated_at IS NULL
 ON CONFLICT DO NOTHING`, businessID, kind, key, notice.JSON())
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	return int(n), err
}
