package platformbilling

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	billing "pay-langgan/internal/services/billing"
	provider "pay-langgan/pkg/payment"
)

type BatchResult struct {
	InvoicesCreated int `json:"invoices_created"`
	SessionsChecked int `json:"sessions_checked"`
	AutopayStarted  int `json:"autopay_started"`
	AutopayChecked  int `json:"autopay_checked"`
	ReviewRequired  int `json:"review_required"`
	StuckCharges    int `json:"stuck_charges"`
	StuckSessions   int `json:"stuck_sessions"`
	Failures        int `json:"failures"`
	TrialsStarted   int `json:"trials_started"`
	TrialsEnded     int `json:"trials_ended"`
	Deactivated     int `json:"deactivated"`
	PricesApplied   int `json:"prices_applied"`
	EmailsQueued    int `json:"emails_queued"`
}

// A charge still "creating" without a provider request ID after
// stuckChargeAge never got a usable answer from Xendit: it may or may not
// have been debited, so an operator has to check it.
const stuckChargeAge = "5 minutes"

// A checkout session still "creating" without a provider session ID after
// stuckSessionAge was never handed to the payer. It is closed so the business
// can start a new checkout; a late webhook for it is still applied.
const stuckSessionAge = "2 minutes"

// sweepStuck closes charges and checkout sessions left in "creating" by a
// crash or timeout between the claim and the provider's answer.
func (s *Service) sweepStuck(ctx context.Context, result *BatchResult) error {
	charges, err := s.db.ExecContext(ctx, `UPDATE platform_autopay_charges SET status='review_required',
 failure_code='charge_outcome_uncertain',updated_at=(NOW() AT TIME ZONE 'UTC')
 WHERE status='creating' AND provider_request_id IS NULL
 AND created_at < (NOW() AT TIME ZONE 'UTC') - INTERVAL '`+stuckChargeAge+`'`)
	if err != nil {
		return err
	}
	n, err := charges.RowsAffected()
	if err != nil {
		return err
	}
	result.StuckCharges += int(n)
	result.ReviewRequired += int(n)
	sessions, err := s.db.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='failed',
 last_error='creation_uncertain',updated_at=(NOW() AT TIME ZONE 'UTC')
 WHERE status='creating' AND provider_session_id IS NULL
 AND created_at < (NOW() AT TIME ZONE 'UTC') - INTERVAL '`+stuckSessionAge+`'`)
	if err != nil {
		return err
	}
	if n, err = sessions.RowsAffected(); err != nil {
		return err
	}
	result.StuckSessions += int(n)
	return nil
}

// markChargeReview hands an unsettled charge to an operator. It runs without
// the batch's cancellation: the provider may already have debited the card.
func (s *Service) markChargeReview(ctx context.Context, id, code string) error {
	_, err := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_autopay_charges SET status='review_required',
 failure_code=$2,next_check_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '10 minutes',updated_at=(NOW() AT TIME ZONE 'UTC')
 WHERE id=$1 AND status IN ('creating','pending','review_required')`, id, code)
	return err
}

// RunOnce uses one claim per transaction. Provider calls are outside database locks.
func (s *Service) RunOnce(ctx context.Context, limit int) (BatchResult, error) {
	var result BatchResult
	if limit < 1 || limit > 1000 {
		return result, fmt.Errorf("limit must be 1..1000")
	}
	applied, err := s.applyScheduledPrices(ctx)
	if err != nil {
		return result, err
	}
	result.PricesApplied = applied
	for i := 0; i < limit; i++ {
		started, err := s.recordTrialStartOne(ctx)
		if err != nil {
			return result, err
		}
		if !started {
			break
		}
		result.TrialsStarted++
	}
	for i := 0; i < limit; i++ {
		ended, err := s.endTrialOne(ctx)
		if err != nil {
			return result, err
		}
		if !ended {
			break
		}
		result.TrialsEnded++
	}
	for i := 0; i < limit; i++ {
		created, err := s.renewOne(ctx)
		if err != nil {
			return result, err
		}
		if !created {
			break
		}
		result.InvoicesCreated++
	}
	for i := 0; i < limit; i++ {
		done, err := s.deactivateOne(ctx)
		if err != nil {
			return result, err
		}
		if !done {
			break
		}
		result.Deactivated++
	}
	queued, err := s.queueReminders(ctx, time.Now().UTC())
	if err != nil {
		return result, err
	}
	result.EmailsQueued += queued
	if err := s.sweepStuck(ctx, &result); err != nil {
		return result, err
	}
	var sessions []struct {
		ID        string `db:"id"`
		SessionID string `db:"provider_session_id"`
	}
	if err := s.db.SelectContext(ctx, &sessions, `SELECT id,provider_session_id FROM platform_checkout_sessions
 WHERE status='active' AND provider_session_id IS NOT NULL AND next_check_at <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY next_check_at, id LIMIT $1`, limit); err != nil {
		return result, err
	}
	for _, row := range sessions {
		// Webhooks settle most sessions; polling is the fallback, checked less
		// often as the session gets older (every 1 to 30 minutes).
		if _, err := s.db.ExecContext(ctx, `UPDATE platform_checkout_sessions SET next_check_at=(NOW() AT TIME ZONE 'UTC')+
 LEAST(GREATEST((NOW() AT TIME ZONE 'UTC')-created_at,INTERVAL '1 minute'),INTERVAL '30 minutes') WHERE id=$1`, row.ID); err != nil {
			return result, err
		}
		response, err := s.provider.GetHostedSession(ctx, row.SessionID)
		result.SessionsChecked++
		if err != nil || response == nil {
			result.Failures++
			continue
		}
		if response.Status != "COMPLETED" && response.Status != "EXPIRED" {
			continue
		}
		var ref string
		if err = s.db.GetContext(ctx, &ref, `SELECT reference_id FROM platform_checkout_sessions WHERE id=$1`, row.ID); err != nil {
			result.Failures++
			continue
		}
		var event sessionEvent
		event.Event = "payment_session.completed"
		if response.Status == "EXPIRED" {
			event.Event = "payment_session.expired"
		}
		event.Data.PaymentSessionID, event.Data.ReferenceID, event.Data.Status = response.PaymentSessionID, ref, response.Status
		event.Data.Currency, event.Data.Amount = response.Currency, response.Amount
		event.Data.PaymentID, event.Data.PaymentTokenID = response.PaymentID, response.PaymentTokenID
		if err = s.applySessionEvent(ctx, event); err != nil {
			result.Failures++
		}
	}
	var charges []struct {
		ID        string `db:"id"`
		RequestID string `db:"provider_request_id"`
	}
	// "creating" with a request ID: Xendit accepted the charge but the worker
	// stopped before recording the outcome.
	if err := s.db.SelectContext(ctx, &charges, `SELECT id,provider_request_id FROM platform_autopay_charges
 WHERE status IN ('creating','pending','review_required') AND provider_request_id IS NOT NULL
 AND next_check_at <= (NOW() AT TIME ZONE 'UTC') ORDER BY next_check_at, id LIMIT $1`, limit); err != nil {
		return result, err
	}
	for _, row := range charges {
		response, err := s.provider.GetRecurringCharge(ctx, row.RequestID)
		result.AutopayChecked++
		if err != nil {
			// The outcome is still unknown: ask again later, status unchanged.
			result.Failures++
			if _, saveErr := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_autopay_charges
 SET next_check_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 minutes' WHERE id=$1`, row.ID); saveErr != nil {
				return result, saveErr
			}
			continue
		}
		if err = s.applyCharge(context.WithoutCancel(ctx), row.ID, response); err != nil {
			result.Failures++
			result.ReviewRequired++
			if saveErr := s.markChargeReview(ctx, row.ID, "settlement_requires_review"); saveErr != nil {
				return result, saveErr
			}
		}
	}
	for i := 0; i < limit; i++ {
		charge, err := s.claimCharge(ctx)
		if err != nil {
			return result, err
		}
		if charge == nil {
			break
		}
		result.AutopayStarted++
		response, err := s.provider.CreateRecurringCharge(ctx, charge.Request)
		if err != nil {
			status, code := "review_required", "charge_outcome_uncertain"
			if isDefinitive(err) {
				status, code = "failed", "provider_rejected"
			}
			if _, saveErr := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_autopay_charges SET status=$2,failure_code=$3,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, charge.ID, status, code); saveErr != nil {
				return result, saveErr
			}
			result.Failures++
			if status == "review_required" {
				result.ReviewRequired++
			}
			continue
		}
		if response == nil || response.PaymentRequestID == "" || response.ReferenceID != charge.Request.ReferenceID {
			result.Failures++
			result.ReviewRequired++
			if saveErr := s.markChargeReview(ctx, charge.ID, "unverified_response"); saveErr != nil {
				return result, saveErr
			}
			continue
		}
		// The request ID is saved first, so a crash before applyCharge leaves a
		// charge the polling above can still settle.
		if _, err = s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_autopay_charges SET provider_request_id=$2,
 next_check_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 minutes' WHERE id=$1`, charge.ID, response.PaymentRequestID); err != nil {
			return result, err
		}
		if err = s.applyCharge(context.WithoutCancel(ctx), charge.ID, response); err != nil {
			// Xendit answered, but the answer cannot settle the invoice (for
			// example SUCCEEDED without a payment ID): never leave it "creating".
			result.Failures++
			result.ReviewRequired++
			if saveErr := s.markChargeReview(ctx, charge.ID, "settlement_requires_review"); saveErr != nil {
				return result, saveErr
			}
		}
	}
	return result, nil
}

func (s *Service) renewOne(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var row struct {
		BusinessID string    `db:"business_id"`
		Anchor     time.Time `db:"billing_anchor"`
		Start      time.Time `db:"paid_through"`
	}
	// A cancelled subscription is billed too once its paid period is over:
	// without auto-debit the invoice waits for manual payment, and the
	// business becomes inactive after the grace period like any other.
	err = tx.GetContext(ctx, &row, `SELECT business_id,COALESCE(billing_anchor,paid_through) AS billing_anchor,paid_through
 FROM platform_subscriptions WHERE status IN ('active','cancelled') AND paid_through <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY paid_through,business_id LIMIT 1 FOR UPDATE SKIP LOCKED`)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	end, err := billing.NextPeriod(row.Anchor, row.Start, "monthly")
	if err != nil {
		return false, err
	}
	plan, err := SubscriptionPlan(ctx, tx, row.BusinessID)
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO platform_invoices(business_id,plan_id,period_start,period_end,amount,due_date)
 VALUES($1,$2,$3,$4,$5,$3) ON CONFLICT(business_id,period_start) DO NOTHING`, row.BusinessID, plan.ID, row.Start, end, plan.PriceAt(row.Start)); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='past_due',next_billing_date=$2,
 grace_ends_at=$3,updated_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id=$1`, row.BusinessID, end, graceEnd(row.Start)); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

type chargeWork struct {
	ID      string
	Request provider.RecurringChargeRequest
}

func (s *Service) claimCharge(ctx context.Context) (*chargeWork, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var row struct {
		InvoiceID string    `db:"invoice_id"`
		Token     string    `db:"payment_token_id"`
		Amount    int64     `db:"amount"`
		Expiry    time.Time `db:"auto_renew_consent_expires_at"`
	}
	err = tx.GetContext(ctx, &row, `SELECT i.id AS invoice_id,s.payment_token_id,i.amount,s.auto_renew_consent_expires_at
 FROM platform_invoices i JOIN platform_subscriptions s ON s.business_id=i.business_id
 WHERE i.status='pending' AND i.due_date <= (NOW() AT TIME ZONE 'UTC') AND s.status='past_due'
 AND s.payment_token_id IS NOT NULL AND s.auto_renew_consent_at IS NOT NULL
 AND s.auto_renew_revoked_at IS NULL AND s.auto_renew_consent_expires_at > (NOW() AT TIME ZONE 'UTC')
 AND i.period_start >= s.auto_renew_consent_at AND i.amount <= COALESCE(s.consented_amount,0)
 AND NOT EXISTS(SELECT 1 FROM platform_autopay_charges ac WHERE ac.invoice_id=i.id)
 AND NOT EXISTS(SELECT 1 FROM platform_checkout_sessions cs WHERE cs.invoice_id=i.id AND cs.status IN ('creating','active'))
 ORDER BY i.due_date,i.id LIMIT 1 FOR UPDATE OF i,s SKIP LOCKED`)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	random := make([]byte, 16)
	if _, err = rand.Read(random); err != nil {
		return nil, err
	}
	reference := "platform_autopay_" + hex.EncodeToString(random)
	var id string
	if err = tx.GetContext(ctx, &id, `INSERT INTO platform_autopay_charges(invoice_id,reference_id,status)
 VALUES($1,$2,'creating') RETURNING id`, row.InvoiceID, reference); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &chargeWork{ID: id, Request: provider.RecurringChargeRequest{ReferenceID: reference, PaymentTokenID: row.Token,
		Amount: row.Amount, ReturnURL: s.returnURL + "/dashboard/tagihan-platform", FrequencyDays: 30, ConsentExpiresAt: row.Expiry}}, nil
}

func (s *Service) applyCharge(ctx context.Context, id string, response *provider.RecurringChargeResponse) error {
	if response == nil || response.PaymentRequestID == "" {
		return fmt.Errorf("missing payment request identity")
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var row struct {
		InvoiceID     string    `db:"invoice_id"`
		BusinessID    string    `db:"business_id"`
		Reference     string    `db:"reference_id"`
		RequestID     *string   `db:"provider_request_id"`
		Amount        int64     `db:"amount"`
		Status        string    `db:"status"`
		InvoiceStatus string    `db:"invoice_status"`
		PeriodStart   time.Time `db:"period_start"`
		PeriodEnd     time.Time `db:"period_end"`
	}
	err = tx.GetContext(ctx, &row, `SELECT ac.invoice_id,i.business_id,ac.reference_id,ac.provider_request_id,
 i.amount,ac.status,i.status AS invoice_status,i.period_start,i.period_end FROM platform_autopay_charges ac
 JOIN platform_invoices i ON i.id=ac.invoice_id WHERE ac.id=$1 FOR UPDATE OF ac,i`, id)
	if err != nil {
		return err
	}
	if row.Reference != response.ReferenceID || row.Amount != response.Amount || response.Currency != "IDR" ||
		(row.RequestID != nil && *row.RequestID != response.PaymentRequestID) {
		return fmt.Errorf("payment request identity mismatch")
	}
	if row.Status == "succeeded" {
		return nil
	}
	status, code := "pending", ""
	switch response.Status {
	case "SUCCEEDED":
		if response.PaymentID == "" || row.InvoiceStatus != "pending" {
			return fmt.Errorf("payment success requires review")
		}
		status = "succeeded"
		if err = MarkInvoicePaid(ctx, tx, row.BusinessID, row.InvoiceID, row.PeriodStart, row.PeriodEnd); err != nil {
			return err
		}
	case "FAILED", "EXPIRED", "CANCELED":
		status, code = "failed", "provider_declined"
	case "REQUIRES_ACTION":
		status, code = "review_required", "customer_action_required"
	case "ACCEPTING_PAYMENTS", "AUTHORIZED":
	default:
		status, code = "review_required", "unknown_provider_status"
	}
	if _, err = tx.ExecContext(ctx, `UPDATE platform_autopay_charges SET provider_request_id=$2,status=$3,
 failure_code=NULLIF($4,''),next_check_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 minutes',
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, id, response.PaymentRequestID, status, code); err != nil {
		return err
	}
	return tx.Commit()
}
