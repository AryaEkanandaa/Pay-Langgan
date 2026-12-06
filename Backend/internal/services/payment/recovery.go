package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"pay-langgan/internal/models"
	provider "pay-langgan/pkg/payment"
)

type MaintenanceResult struct {
	AutopayStarted    int `json:"autopay_started"`
	AutopayChecked    int `json:"autopay_checked"`
	WebhooksProcessed int `json:"webhooks_processed"`
	SessionsChecked   int `json:"sessions_checked"`
	ReviewRequired    int `json:"review_required"`
	Failures          int `json:"failures"`
	// TrialCancelReview counts Midtrans trial card authorizations whose cancel
	// did not go through after repeated attempts (cancel_status 'review').
	TrialCancelReview int `json:"trial_cancel_review"`
}

// RunMaintenance reserves bounded batches. A lease makes work recoverable after
// process death; state transitions themselves are protected by database locks.
func (s *CheckoutService) RunMaintenance(ctx context.Context, limit int) (MaintenanceResult, error) {
	var result MaintenanceResult
	if limit < 1 || limit > 1000 {
		return result, fmt.Errorf("payment batch limit must be 1..1000")
	}
	result.Failures += s.reconcileOpenTrialCards(ctx, limit)
	if err := s.runTrialAuthorizationMaintenance(ctx, limit, &result); err != nil {
		return result, err
	}
	if err := s.releaseExpiredTrialCards(ctx, s.db, limit); err != nil {
		return result, err
	}
	if _, err := s.db.ExecContext(ctx, `WITH expired AS (SELECT bucket_key FROM checkout_rate_limits WHERE window_start<(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 hour' ORDER BY window_start LIMIT $1)
 DELETE FROM checkout_rate_limits r USING expired WHERE r.bucket_key=expired.bucket_key`, limit*10); err != nil {
		return result, err
	}
	if _, err := s.db.ExecContext(ctx, `WITH candidate AS (
 SELECT id FROM checkout_sessions WHERE status IN ('created','failed') AND expires_at <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY expires_at,id FOR UPDATE SKIP LOCKED LIMIT $1)
 UPDATE checkout_sessions cs SET status='expired',updated_at=(NOW() AT TIME ZONE 'UTC')
 FROM candidate WHERE cs.id=candidate.id`, limit); err != nil {
		return result, err
	}
	// Give back coupon uses held by orders whose checkout has just expired.
	if _, err := s.cancelExpiredCouponOrders(ctx, limit); err != nil {
		return result, err
	}
	var events []string
	if err := s.db.SelectContext(ctx, &events, `SELECT id FROM webhook_events WHERE provider='xendit'
 AND event_type IN ('payment_session.completed','payment_session.expired')
 AND processed=FALSE AND dead_letter_at IS NULL AND next_attempt_at <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY next_attempt_at,id LIMIT $1`, limit); err != nil {
		return result, err
	}
	for _, id := range events {
		processed, err := s.ProcessStoredWebhook(ctx, id)
		if err != nil {
			result.Failures++
		}
		if processed {
			result.WebhooksProcessed++
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
	}
	// Reserve just one session at a time so a long batch cannot outlive leases
	// of records it has not started yet. Each provider call has a 15s timeout.
	for i := 0; i < limit; i++ {
		var id string
		err := s.db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM checkout_sessions WHERE status IN ('creating','active')
 AND next_reconcile_at <= (NOW() AT TIME ZONE 'UTC')
 AND updated_at <= (NOW() AT TIME ZONE 'UTC') - INTERVAL '30 seconds'
 ORDER BY next_reconcile_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE checkout_sessions cs SET next_reconcile_at=(NOW() AT TIME ZONE 'UTC') + INTERVAL '2 minutes',
 reconcile_attempts=reconcile_attempts+1 FROM candidate WHERE cs.id=candidate.id RETURNING cs.id`).Scan(&id)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return result, err
		}
		record, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return result, err
		}
		if record == nil {
			continue
		}
		if record.ProviderSessionID == nil {
			result.ReviewRequired++
			if err := s.noteRecovery(ctx, id, "awaiting_session_identity", true, 10*time.Minute); err != nil {
				return result, err
			}
			continue
		}
		result.SessionsChecked++
		if err := s.reconcileRecord(ctx, record, *record.ProviderSessionID); err != nil {
			result.Failures++
			result.ReviewRequired++
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			if err := s.noteRecovery(ctx, id, "provider_reconciliation_failed", true, 5*time.Minute); err != nil {
				return result, err
			}
		} else if err := s.noteRecovery(ctx, id, "", false, 2*time.Minute); err != nil {
			return result, err
		}
	}
	if err := s.runAutopay(ctx, limit, &result); err != nil {
		return result, err
	}
	return result, nil
}

func (s *CheckoutService) noteRecovery(ctx context.Context, id string, code string, review bool, delay time.Duration) error {
	_, err := s.db.ExecContext(ctx, `UPDATE checkout_sessions SET last_error=NULLIF($2,''),review_required=$3,next_reconcile_at=$4
 WHERE id=$1 AND status IN ('creating','active')`, id, code, review, time.Now().UTC().Add(delay))
	return err
}

// RecoverCheckout can supply an ID found in the provider dashboard when the
// creation response was lost. The ID, reference, currency and amount are verified
// over the provider API before any local payment status is changed.
func (s *CheckoutService) RecoverCheckout(ctx context.Context, id string, sessionID string) error {
	record, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("checkout not found")
	}
	if record.Status != "creating" && record.Status != "active" {
		return fmt.Errorf("checkout is not recoverable")
	}
	if sessionID == "" && record.ProviderSessionID != nil {
		sessionID = *record.ProviderSessionID
	}
	if sessionID == "" {
		return fmt.Errorf("provider session ID is required; never recreate an uncertain session")
	}
	if err := s.reconcileRecord(ctx, record, sessionID); err != nil {
		return err
	}
	return s.noteRecovery(ctx, id, "", false, 2*time.Minute)
}

func (s *CheckoutService) reconcileRecord(ctx context.Context, record *models.CheckoutRecord, sessionID string) error {
	if record.Provider == "midtrans" {
		if record.CheckoutMode == "CORE" {
			gateway, err := s.gatewayForBusiness(ctx, record.BusinessID)
			if err != nil {
				return err
			}
			if gateway == nil || gateway.Config.Provider != "midtrans" {
				return fmt.Errorf("Midtrans gateway configuration changed")
			}
			transaction, err := s.midtransCardProvider(gateway).GetCardTransaction(ctx, record.ReferenceID)
			if err != nil {
				return err
			}
			return s.acceptMidtransCardTransaction(ctx, record, gateway, transaction)
		}
		if record.ProviderSessionID == nil || *record.ProviderSessionID != sessionID {
			return fmt.Errorf("provider session identity conflict")
		}
		if record.Status == "creating" {
			if err := s.repo.Activate(ctx, record.ID, record.InvoiceID, "midtrans", record.InvoiceAmount, sessionID, record.ExpiresAt); err != nil {
				return err
			}
		}
		return s.reconcileMidtransSnap(ctx, record)
	}
	if record.ProviderSessionID != nil && *record.ProviderSessionID != sessionID {
		return fmt.Errorf("provider session identity conflict")
	}
	accountProvider, err := s.xenditForBusiness(ctx, record.BusinessID)
	if err != nil {
		return err
	}
	session, err := accountProvider.GetCardSession(ctx, sessionID, record.ReferenceID)
	if err != nil {
		return err
	}
	if session == nil || session.PaymentSessionID != sessionID || session.ReferenceID != record.ReferenceID ||
		session.Currency != "IDR" || float64(session.Amount) != record.InvoiceAmount {
		return fmt.Errorf("provider session does not match checkout")
	}
	switch session.Status {
	case "ACTIVE":
		if session.ExpiresAt.IsZero() {
			return fmt.Errorf("provider session expiry missing")
		}
		if record.Status == "creating" {
			if session.Mode != "COMPONENTS" {
				return fmt.Errorf("recovered session must use components")
			}
			if err := s.repo.RememberSession(ctx, record.ID, sessionID); err != nil {
				return err
			}
			if err := s.repo.Activate(ctx, record.ID, record.InvoiceID, "xendit", record.InvoiceAmount, sessionID, session.ExpiresAt); err != nil {
				return err
			}
		}
		// Local expiry is not proof of non-payment. Keep blocking new sessions
		// until Xendit confirms a terminal result.
		return nil
	case "COMPLETED", "EXPIRED":
		event := sessionEvent(session)
		tx, err := s.db.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := s.applySessionEvent(ctx, tx, event); err != nil {
			return err
		}
		return tx.Commit()
	default:
		// CANCELED and future statuses require review until their payment
		// semantics are explicitly supported. Do not infer a failed payment.
		return fmt.Errorf("provider session status requires review")
	}
}

func sessionEvent(session *provider.XenditSessionResponse) xenditSessionWebhook {
	var event xenditSessionWebhook
	event.Event = "payment_session.expired"
	if session.Status == "COMPLETED" {
		event.Event = "payment_session.completed"
	}
	event.Data.PaymentSessionID = session.PaymentSessionID
	event.Data.ReferenceID = session.ReferenceID
	event.Data.Status = session.Status
	event.Data.Currency = session.Currency
	event.Data.Amount = session.Amount
	event.Data.PaymentID = session.PaymentID
	event.Data.PaymentRequestID = session.PaymentRequestID
	event.Data.PaymentTokenID = session.PaymentTokenID
	return event
}

// reconcileMidtransSnap asks the Core API, authenticated with the business's
// Server Key, for the Snap order when its notification did not arrive. The
// answer is applied through the same path as a signed notification. A Snap
// checkout is never expired before its own expiry: the payer may still be on
// the Snap page.
func (s *CheckoutService) reconcileMidtransSnap(ctx context.Context, record *models.CheckoutRecord) error {
	gateway, err := s.gatewayForBusiness(ctx, record.BusinessID)
	if err != nil {
		return err
	}
	if gateway == nil || gateway.Config.Provider != "midtrans" {
		return fmt.Errorf("Midtrans gateway configuration changed")
	}
	transaction, err := s.midtransCardProvider(gateway).GetCardTransaction(ctx, record.ReferenceID)
	expired := !record.ExpiresAt.After(time.Now())
	if err != nil {
		var apiErr *provider.MidtransAPIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			// Midtrans has no transaction: the payer never chose a payment method.
			if expired {
				return s.expireMidtransSnap(ctx, record.ID)
			}
			return nil
		}
		return err
	}
	if transaction == nil {
		return fmt.Errorf("missing Midtrans transaction")
	}
	amount, err := strconv.ParseFloat(transaction.GrossAmount, 64)
	if err != nil || amount != record.InvoiceAmount || transaction.OrderID != record.ReferenceID || transaction.TransactionID == "" ||
		(transaction.MerchantID != "" && transaction.MerchantID != gateway.Config.MidtransMerchantID) ||
		(transaction.Currency != "" && transaction.Currency != "IDR") {
		return fmt.Errorf("Midtrans transaction does not match checkout")
	}
	if transaction.TransactionStatus == "expire" && !expired {
		return nil
	}
	_, err = s.applyMidtransNotification(ctx, gateway, midtransNotification{
		OrderID: transaction.OrderID, TransactionID: transaction.TransactionID, MerchantID: transaction.MerchantID,
		StatusCode: transaction.StatusCode, GrossAmount: transaction.GrossAmount,
		TransactionStatus: transaction.TransactionStatus, FraudStatus: transaction.FraudStatus,
	})
	return err
}

func (s *CheckoutService) expireMidtransSnap(ctx context.Context, id string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var paymentID *string
	err = tx.GetContext(ctx, &paymentID, `UPDATE checkout_sessions SET status='expired',review_required=FALSE,last_error=NULL,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1 AND status IN ('creating','active') RETURNING payment_id`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if paymentID != nil {
		if _, err = tx.ExecContext(ctx, `UPDATE payments SET status='failed' WHERE id=$1 AND status='pending'`, *paymentID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
