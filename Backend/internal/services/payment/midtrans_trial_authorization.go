package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// A Midtrans trial card is verified by holding a small amount on the card
// (credit_card.type=authorize with save_token_id=true) and cancelling that
// authorization right away. The saved token comes only from Midtrans: the
// charge response or a signed notification, never from the browser.

const (
	trialAuthPrefix = "trial_auth_"
	// DefaultMidtransTrialAuthAmount is held on the card when
	// MIDTRANS_TRIAL_AUTH_AMOUNT is not set.
	DefaultMidtransTrialAuthAmount int64 = 10000
	// Each attempt holds money on a card; the cap also stops a trial link from
	// being used to test many stolen cards.
	maxTrialAuthorizations = 5
	// After this many failed cancels the authorization needs a person to look
	// at it. Maintenance still checks it once a day until Midtrans reports it
	// cancelled or expired.
	trialCancelReviewAfter = 8
)

type MidtransTrialProvider interface {
	MidtransCardProvider
	CancelTransaction(context.Context, string) (*provider.MidtransCardTransaction, error)
}

type MidtransTrialAuthorizationRequest struct {
	TokenID string `json:"token_id"`
}

// SetMidtransTrialAuthAmount sets the amount held to verify a trial card
// (MIDTRANS_TRIAL_AUTH_AMOUNT). Zero or less uses the default.
func (s *CheckoutService) SetMidtransTrialAuthAmount(amount int64) {
	s.trialAuthAmount = amount
}

func (s *CheckoutService) midtransTrialAmount() int64 {
	if s.trialAuthAmount > 0 {
		return s.trialAuthAmount
	}
	return DefaultMidtransTrialAuthAmount
}

func (s *CheckoutService) midtransTrialProvider(gateway *BusinessGatewayRuntime) (MidtransTrialProvider, error) {
	p, ok := s.midtransCardProvider(gateway).(MidtransTrialProvider)
	if !ok {
		return nil, fmt.Errorf("Midtrans provider cannot cancel transactions")
	}
	return p, nil
}

type trialAuthorization struct {
	ID                string    `db:"id"`
	SessionID         string    `db:"trial_card_session_id"`
	BusinessID        string    `db:"business_id"`
	OrderID           string    `db:"order_id"`
	Amount            int64     `db:"amount"`
	Status            string    `db:"status"`
	AuthenticationURL *string   `db:"authentication_url"`
	SavedTokenID      *string   `db:"saved_token_id"`
	CancelStatus      string    `db:"cancel_status"`
	CancelAttempts    int       `db:"cancel_attempts"`
	CreatedAt         time.Time `db:"created_at"`
}

const trialAuthSelect = `SELECT id,trial_card_session_id,business_id,order_id,amount,status,authentication_url,saved_token_id,cancel_status,cancel_attempts,created_at FROM trial_card_authorizations `

func (s *CheckoutService) trialAuthorization(ctx context.Context, where string, args ...any) (*trialAuthorization, error) {
	var row trialAuthorization
	err := s.db.GetContext(ctx, &row, trialAuthSelect+where, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *CheckoutService) latestTrialAuthorization(ctx context.Context, r *trialCardRecord) (*trialAuthorization, error) {
	return s.trialAuthorization(ctx, `WHERE trial_card_session_id=$1 AND business_id=$2 ORDER BY created_at DESC,id DESC LIMIT 1`, r.ID, r.BusinessID)
}

func trialAutopayEligible(r *trialCardRecord) bool {
	return (r.Cycle == "monthly" || r.Cycle == "yearly") && r.Amount >= 5000 && r.Amount <= 200000000 && r.Amount == float64(int64(r.Amount))
}

// midtransTrialGateway checks the session still belongs to the gateway
// account it was started with, and that this account can verify a card.
func (s *CheckoutService) midtransTrialGateway(ctx context.Context, r *trialCardRecord) (*BusinessGatewayRuntime, MidtransTrialProvider, error) {
	gateway, err := s.checkTrialAccount(ctx, r)
	if err != nil {
		return nil, nil, err
	}
	if gateway == nil || gateway.Config.Provider != "midtrans" || gateway.Config.MidtransMerchantID == "" {
		return nil, nil, fmt.Errorf("%w: gateway Midtrans belum lengkap", utils.ErrConflict)
	}
	p, err := s.midtransTrialProvider(gateway)
	if err != nil {
		return nil, nil, err
	}
	return gateway, p, nil
}

// AuthorizeMidtransTrialCard holds the verification amount on the card the
// browser tokenized (getCardToken). A retry while an attempt is open resumes
// that attempt instead of charging again.
func (s *CheckoutService) AuthorizeMidtransTrialCard(ctx context.Context, token string, req MidtransTrialAuthorizationRequest) (*models.MidtransCardCheckoutResponse, error) {
	tokenID := strings.TrimSpace(req.TokenID)
	if tokenID == "" || len(tokenID) > 255 {
		return nil, fmt.Errorf("%w: token kartu diperlukan", utils.ErrBadRequest)
	}
	r, err := s.trialRecord(ctx, token)
	if err != nil {
		return nil, err
	}
	if r.Provider != "midtrans" {
		return nil, utils.ErrConflict
	}
	if r.Status == "completed" {
		return &models.MidtransCardCheckoutResponse{Status: "completed"}, nil
	}
	if r.Status != "active" || !r.Expires.After(time.Now()) {
		return nil, fmt.Errorf("%w: mulai pendaftaran kartu dan berikan persetujuan terlebih dahulu", utils.ErrConflict)
	}
	if !trialAutopayEligible(r) {
		return nil, fmt.Errorf("%w: nilai tagihan setelah trial belum memenuhi batas debit otomatis kartu", utils.ErrBadRequest)
	}
	gateway, p, err := s.midtransTrialGateway(ctx, r)
	if err != nil {
		return nil, err
	}
	// Once Midtrans has refused an authorization for this account, the card is
	// registered without a hold instead of being charged again.
	unsupported, err := s.trialAuthorizeUnsupported(ctx, s.db, r)
	if err != nil {
		return nil, err
	}
	if unsupported {
		return &models.MidtransCardCheckoutResponse{Status: midtransTrialRegisterRequired}, nil
	}
	open, err := s.trialAuthorization(ctx, `WHERE trial_card_session_id=$1 AND business_id=$2 AND status IN ('charging','pending')`, r.ID, r.BusinessID)
	if err != nil {
		return nil, err
	}
	if open != nil {
		if err = s.refreshTrialAuthorization(ctx, r, gateway, p, open, ""); err != nil {
			return nil, err
		}
		if open, err = s.trialAuthorization(ctx, `WHERE id=$1`, open.ID); err != nil {
			return nil, err
		}
		switch open.Status {
		case "charging":
			return nil, fmt.Errorf("%w: verifikasi kartu masih diproses; tunggu sebentar lalu coba lagi", utils.ErrConflict)
		case "pending", "authorized":
			return s.trialAuthorizationResult(ctx, r, open.ID)
		}
		// The open attempt failed; a new card may be tried.
	}
	// A verified card waiting for its saved token is not charged again.
	waiting, err := s.trialAuthorization(ctx, `WHERE trial_card_session_id=$1 AND business_id=$2 AND status='authorized' AND saved_token_id IS NULL`, r.ID, r.BusinessID)
	if err != nil {
		return nil, err
	}
	if waiting != nil {
		return s.trialAuthorizationResult(ctx, r, waiting.ID)
	}
	var attempts int
	if err = s.db.GetContext(ctx, &attempts, `SELECT count(*) FROM trial_card_authorizations WHERE trial_card_session_id=$1 AND business_id=$2`, r.ID, r.BusinessID); err != nil {
		return nil, err
	}
	if attempts >= maxTrialAuthorizations {
		return nil, fmt.Errorf("%w: terlalu banyak percobaan verifikasi kartu untuk tautan ini", utils.ErrConflict)
	}
	suffix, err := secureToken(18)
	if err != nil {
		return nil, err
	}
	amount := s.midtransTrialAmount()
	row := &trialAuthorization{SessionID: r.ID, BusinessID: r.BusinessID, OrderID: trialAuthPrefix + suffix, Amount: amount, Status: "charging", CancelStatus: "not_needed", CreatedAt: time.Now()}
	// The order ID is stored before the charge, so a lost response is looked
	// up by order ID and never charged again.
	err = s.db.QueryRowContext(ctx, `INSERT INTO trial_card_authorizations(trial_card_session_id,business_id,order_id,amount)
 VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING id`, r.ID, r.BusinessID, row.OrderID, amount).Scan(&row.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: verifikasi kartu masih diproses; tunggu sebentar lalu coba lagi", utils.ErrConflict)
	}
	if err != nil {
		return nil, err
	}
	transaction, chargeErr := p.ChargeCard(ctx, provider.MidtransCardRequest{
		OrderID: row.OrderID, Amount: amount, TokenID: tokenID, Name: r.Name, Email: r.Email,
		Phone: strings.TrimPrefix(r.Mobile, "+"), Authorize: true, SaveToken: true,
	})
	recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if chargeErr != nil {
		var apiErr *provider.MidtransAPIError
		if errors.As(chargeErr, &apiErr) && apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 && apiErr.StatusCode != 406 && apiErr.StatusCode != 409 {
			// Midtrans rejects some requests before creating a transaction, so its
			// message (no card data) is the only record of why.
			slog.Info("midtrans_trial_charge_rejected", "order_id", row.OrderID, "status_code", apiErr.StatusCode, "message", apiErr.Message)
			if midtransAuthorizeUnsupported(apiErr) {
				if err = s.failTrialAuthorization(recoveryCtx, nil, row, trialAuthorizeUnsupportedReason, false); err != nil {
					return nil, err
				}
				return &models.MidtransCardCheckoutResponse{Status: midtransTrialRegisterRequired}, nil
			}
			if err = s.failTrialAuthorization(recoveryCtx, nil, row, fmt.Sprintf("charge_rejected_%d", apiErr.StatusCode), false); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: kartu ditolak. Periksa data kartu atau gunakan kartu lain", utils.ErrConflict)
		}
		// The outcome is unknown: payment maintenance looks it up by order ID.
		slog.Warn("midtrans_trial_authorization_uncertain", "order_id", row.OrderID, "error", chargeErr)
		return nil, fmt.Errorf("%w: hasil verifikasi kartu belum diketahui; tunggu sebentar lalu muat ulang halaman", utils.ErrConflict)
	}
	if err = s.applyTrialAuthorization(recoveryCtx, r, gateway, p, row, transaction, transaction.SavedTokenID); err != nil {
		return nil, err
	}
	return s.trialAuthorizationResult(recoveryCtx, r, row.ID)
}

func (s *CheckoutService) trialAuthorizationResult(ctx context.Context, r *trialCardRecord, id string) (*models.MidtransCardCheckoutResponse, error) {
	var status string
	if err := s.db.GetContext(ctx, &status, `SELECT status FROM trial_card_sessions WHERE id=$1`, r.ID); err != nil {
		return nil, err
	}
	if status == "completed" {
		return &models.MidtransCardCheckoutResponse{Status: "completed"}, nil
	}
	row, err := s.trialAuthorization(ctx, `WHERE id=$1`, id)
	if err != nil || row == nil {
		return nil, fmt.Errorf("load trial authorization: %w", err)
	}
	switch row.Status {
	case "pending":
		if row.AuthenticationURL != nil {
			return &models.MidtransCardCheckoutResponse{Status: "pending", AuthenticationURL: *row.AuthenticationURL}, nil
		}
		return &models.MidtransCardCheckoutResponse{Status: "pending"}, nil
	case "authorized", "charging":
		// Verified, waiting for the saved token from Midtrans' notification.
		return &models.MidtransCardCheckoutResponse{Status: "verifying"}, nil
	default:
		return nil, fmt.Errorf("%w: kartu tidak dapat diverifikasi. Gunakan kartu lain", utils.ErrConflict)
	}
}

// VerifyMidtransTrialCard is called by the browser after 3-D Secure. The
// browser only asks for a check; the outcome comes from the Core API.
func (s *CheckoutService) VerifyMidtransTrialCard(ctx context.Context, token string) (*models.PublicCheckoutResponse, error) {
	r, err := s.trialRecord(ctx, token)
	if err != nil {
		return nil, err
	}
	if r.Provider != "midtrans" {
		return nil, utils.ErrConflict
	}
	if r.Status != "completed" {
		row, err := s.latestTrialAuthorization(ctx, r)
		if err != nil {
			return nil, err
		}
		if row != nil && (row.Status == "charging" || row.Status == "pending" || row.Status == "authorized" && row.SavedTokenID == nil) {
			gateway, p, err := s.midtransTrialGateway(ctx, r)
			if err != nil {
				return nil, err
			}
			if err = s.refreshTrialAuthorization(ctx, r, gateway, p, row, ""); err != nil {
				return nil, err
			}
		}
	}
	return s.getTrialCard(ctx, token)
}

// refreshTrialAuthorization reads the attempt's state with the server key.
// notifiedToken is a saved token from a signed Midtrans notification.
func (s *CheckoutService) refreshTrialAuthorization(ctx context.Context, r *trialCardRecord, gateway *BusinessGatewayRuntime, p MidtransTrialProvider, row *trialAuthorization, notifiedToken string) error {
	transaction, err := p.GetCardTransaction(ctx, row.OrderID)
	if err != nil {
		var apiErr *provider.MidtransAPIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			// Midtrans never received the charge. Give an in-flight request
			// time to arrive before calling it lost.
			if row.Status == "charging" && time.Since(row.CreatedAt) > 2*time.Minute {
				return s.failTrialAuthorization(ctx, p, row, "not_found", false)
			}
			return nil
		}
		return fmt.Errorf("check Midtrans trial authorization: %w", err)
	}
	savedToken := transaction.SavedTokenID
	if savedToken == "" {
		savedToken = notifiedToken
	}
	return s.applyTrialAuthorization(ctx, r, gateway, p, row, transaction, savedToken)
}

// applyTrialAuthorization records a Core API response for the attempt.
// Only an authorization from this merchant, for this order and amount, with
// an approved bank response, is accepted.
func (s *CheckoutService) applyTrialAuthorization(ctx context.Context, r *trialCardRecord, gateway *BusinessGatewayRuntime, p MidtransTrialProvider, row *trialAuthorization, t *provider.MidtransCardTransaction, savedToken string) error {
	if t == nil {
		return fmt.Errorf("missing Midtrans transaction")
	}
	amount, err := strconv.ParseFloat(t.GrossAmount, 64)
	if err != nil || amount != math.Trunc(amount) || int64(amount) != row.Amount || t.OrderID != row.OrderID ||
		t.TransactionID == "" || t.PaymentType != "credit_card" || (t.Currency != "" && t.Currency != "IDR") {
		return fmt.Errorf("Midtrans trial authorization does not match its order")
	}
	// Core API responses do not always carry merchant_id. The request is
	// authenticated with this business' server key; when sent, it must match.
	merchantOK := t.MerchantID == "" || t.MerchantID == gateway.Config.MidtransMerchantID
	switch t.TransactionStatus {
	case "pending":
		if !merchantOK {
			return s.failTrialAuthorization(ctx, p, row, "merchant_mismatch", true)
		}
		if t.RedirectURL != "" && !provider.ValidMidtransAuthenticationURL(t.RedirectURL) {
			return fmt.Errorf("invalid Midtrans authentication URL")
		}
		if t.RedirectURL == "" && row.AuthenticationURL == nil {
			// 3-D Secure cannot be completed without its page.
			return s.failTrialAuthorization(ctx, p, row, "authentication_url_missing", true)
		}
		_, err = s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET status='pending',transaction_id=$2,
 authentication_url=COALESCE(NULLIF($3,''),authentication_url),updated_at=NOW() WHERE id=$1 AND status IN ('charging','pending')`, row.ID, t.TransactionID, t.RedirectURL)
		if err == nil && time.Since(row.CreatedAt) > 24*time.Hour {
			// 3-D Secure was abandoned.
			return s.failTrialAuthorization(ctx, p, row, "abandoned", true)
		}
		return err
	case "authorize":
		reason := ""
		switch {
		case !merchantOK:
			reason = "merchant_mismatch"
		case t.ChannelResponseCode != "00":
			reason = "channel_response"
		case t.FraudStatus != "" && t.FraudStatus != "accept":
			reason = "fraud_" + t.FraudStatus
		}
		if reason != "" {
			return s.failTrialAuthorization(ctx, p, row, reason, true)
		}
		if _, err = s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET status='authorized',transaction_id=$2,
 cancel_status=CASE WHEN cancel_status='not_needed' THEN 'pending' ELSE cancel_status END,
 next_cancel_at=COALESCE(next_cancel_at,NOW()),updated_at=NOW() WHERE id=$1 AND status IN ('charging','pending','authorized')`, row.ID, t.TransactionID); err != nil {
			return err
		}
		row.Status = "authorized"
		var tokenErr error
		if savedToken != "" {
			tokenErr = s.acceptTrialToken(ctx, r, row, savedToken)
		}
		// Release the held amount at once. A failed cancel does not undo the
		// verified card: maintenance retries it.
		if _, err = s.cancelTrialAuthorization(ctx, p, row.ID); err != nil {
			slog.Warn("midtrans_trial_authorization_cancel_deferred", "order_id", row.OrderID, "error", err)
		}
		return tokenErr
	case "capture", "settlement":
		// Not an authorization: void it rather than keep the customer's money.
		return s.failTrialAuthorization(ctx, p, row, "unexpected_"+t.TransactionStatus, true)
	case "cancel", "expire":
		final := "cancelled"
		if t.TransactionStatus == "expire" {
			final = "released"
		}
		_, err = s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET
 status=CASE WHEN status IN ('charging','pending') THEN 'failed' ELSE status END,
 failure_reason=CASE WHEN status IN ('charging','pending') THEN COALESCE(failure_reason,$2) ELSE failure_reason END,
 cancel_status=CASE WHEN cancel_status IN ('pending','review') THEN $3 ELSE cancel_status END,
 cancelled_at=CASE WHEN cancel_status IN ('pending','review') THEN NOW() ELSE cancelled_at END,
 next_cancel_at=CASE WHEN cancel_status IN ('pending','review') THEN NULL ELSE next_cancel_at END,
 updated_at=NOW() WHERE id=$1`, row.ID, t.TransactionStatus, final)
		return err
	case "deny", "failure":
		// Declined by the bank or by 3-D Secure: nothing is held.
		return s.failTrialAuthorization(ctx, p, row, t.TransactionStatus, false)
	default:
		return fmt.Errorf("unsupported Midtrans trial authorization status")
	}
}

// acceptTrialToken stores the saved token of a verified authorization and
// starts the trial. A second, different token for the same order is refused.
func (s *CheckoutService) acceptTrialToken(ctx context.Context, r *trialCardRecord, row *trialAuthorization, savedToken string) error {
	if !midtransSavedToken.MatchString(savedToken) || !strings.ContainsAny(savedToken, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_-") {
		return fmt.Errorf("%w: invalid Midtrans saved token", utils.ErrBadRequest)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET saved_token_id=$2,updated_at=NOW()
 WHERE id=$1 AND status='authorized' AND (saved_token_id IS NULL OR saved_token_id=$2)`, row.ID, savedToken)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		slog.Warn("midtrans_trial_saved_token_mismatch", "order_id", row.OrderID)
		return fmt.Errorf("%w: Midtrans saved token does not match the authorization", utils.ErrBadRequest)
	}
	err = s.completeTrialCard(ctx, r, savedToken, "provider_confirmed", row.OrderID)
	if errors.Is(err, utils.ErrConflict) {
		// The session expired or was cancelled meanwhile. The card is not
		// enrolled; the authorization is still cancelled.
		slog.Warn("midtrans_trial_not_started", "order_id", row.OrderID)
		return nil
	}
	return err
}

func (s *CheckoutService) failTrialAuthorization(ctx context.Context, p MidtransTrialProvider, row *trialAuthorization, reason string, needsCancel bool) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET status='failed',failure_reason=COALESCE(failure_reason,$2),
 cancel_status=CASE WHEN $3 AND cancel_status='not_needed' THEN 'pending' ELSE cancel_status END,
 next_cancel_at=CASE WHEN $3 AND cancel_status IN ('not_needed','pending','review') THEN COALESCE(next_cancel_at,NOW()) ELSE next_cancel_at END,
 updated_at=NOW() WHERE id=$1 AND status IN ('charging','pending')`, row.ID, reason, needsCancel); err != nil {
		return err
	}
	slog.Info("midtrans_trial_authorization_failed", "order_id", row.OrderID, "reason", reason)
	row.Status = "failed"
	if needsCancel && p != nil {
		if _, err := s.cancelTrialAuthorization(ctx, p, row.ID); err != nil {
			slog.Warn("midtrans_trial_authorization_cancel_deferred", "order_id", row.OrderID, "error", err)
		}
	}
	return nil
}

// cancelTrialAuthorization voids the held amount. It is safe to repeat: the
// Core API status decides whether a failed cancel already took effect.
// It reports whether the authorization now needs review.
func (s *CheckoutService) cancelTrialAuthorization(ctx context.Context, p MidtransTrialProvider, id string) (bool, error) {
	row, err := s.trialAuthorization(ctx, `WHERE id=$1`, id)
	if err != nil || row == nil {
		return false, err
	}
	if row.CancelStatus != "pending" && row.CancelStatus != "review" {
		return false, nil
	}
	transaction, cancelErr := p.CancelTransaction(ctx, row.OrderID)
	if cancelErr == nil && transaction.OrderID == row.OrderID && transaction.TransactionStatus == "cancel" {
		return false, s.finishTrialCancel(ctx, row.ID, "cancelled")
	}
	code := "unexpected_response"
	var apiErr *provider.MidtransAPIError
	switch {
	case errors.As(cancelErr, &apiErr) && apiErr.StatusCode == 412:
		// BNI and Mandiri only allow it after capture; the hold then ends
		// when the authorization expires.
		code = "cancel_not_allowed"
	case errors.As(cancelErr, &apiErr):
		code = fmt.Sprintf("cancel_rejected_%d", apiErr.StatusCode)
	case cancelErr != nil:
		code = "cancel_request_failed"
	}
	// The cancel may have taken effect without a readable answer, or the
	// authorization may have ended already.
	if status, err := p.GetCardTransaction(ctx, row.OrderID); err == nil && status.OrderID == row.OrderID {
		switch status.TransactionStatus {
		case "cancel":
			return false, s.finishTrialCancel(ctx, row.ID, "cancelled")
		case "expire", "deny", "failure":
			return false, s.finishTrialCancel(ctx, row.ID, "released")
		}
	}
	attempts := row.CancelAttempts + 1
	next := "pending"
	delay := time.Minute << min(attempts-1, 10)
	if attempts >= trialCancelReviewAfter {
		next, delay = "review", 24*time.Hour
	}
	if delay > 12*time.Hour && next == "pending" {
		delay = 12 * time.Hour
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET cancel_status=$2,cancel_attempts=$3,cancel_error=$4,
 next_cancel_at=NOW()+make_interval(secs => $5),updated_at=NOW() WHERE id=$1 AND cancel_status IN ('pending','review')`,
		row.ID, next, attempts, code, int64(delay/time.Second)); err != nil {
		return false, err
	}
	if next == "review" {
		// Recorded for review; not a failure of this maintenance run.
		slog.Warn("midtrans_trial_authorization_review", "order_id", row.OrderID, "attempts", attempts, "cancel_error", code)
		return true, nil
	}
	return false, fmt.Errorf("cancel Midtrans trial authorization: %s", code)
}

func (s *CheckoutService) finishTrialCancel(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET cancel_status=$2,cancelled_at=NOW(),next_cancel_at=NULL,
 cancel_error=NULL,updated_at=NOW() WHERE id=$1 AND cancel_status IN ('pending','review')`, id, status)
	return err
}

// trialAuthorizationNotification handles a signed Midtrans notification for
// a trial verification order. The status is read again with the server key;
// the notification adds only the saved token.
func (s *CheckoutService) trialAuthorizationNotification(ctx context.Context, gateway *BusinessGatewayRuntime, event midtransNotification, payload []byte) (bool, error) {
	row, err := s.trialAuthorization(ctx, `WHERE order_id=$1 AND business_id=$2`, event.OrderID, gateway.BusinessID)
	if err != nil {
		return false, err
	}
	if row == nil {
		slog.Info("midtrans_notification_ignored", "reason", "trial_authorization_not_found")
		return false, nil
	}
	var r trialCardRecord
	if err = s.db.GetContext(ctx, &r, trialCardSelect+` WHERE t.id=$1 AND t.business_id=$2`, row.SessionID, row.BusinessID); err != nil {
		return false, err
	}
	_, p, err := s.midtransTrialGateway(ctx, &r)
	if err != nil {
		// Signed by this business' current account, but the session was
		// started with another one: the maintenance job reports it.
		slog.Warn("midtrans_notification_ignored", "reason", "trial_gateway_changed", "order_id", row.OrderID)
		return false, nil
	}
	var extra struct {
		SavedTokenID string `json:"saved_token_id"`
	}
	_ = json.Unmarshal(payload, &extra)
	notifiedToken := ""
	if event.TransactionStatus == "authorize" && event.StatusCode == "200" {
		notifiedToken = extra.SavedTokenID
	}
	if row.Status == "authorized" {
		// Verified earlier with the server key (its status may already be
		// "cancel"): the signed notification only supplies the token.
		if notifiedToken != "" {
			return false, s.acceptTrialToken(ctx, &r, row, notifiedToken)
		}
		if row.CancelStatus == "pending" || row.CancelStatus == "review" {
			return false, s.refreshTrialAuthorization(ctx, &r, gateway, p, row, "")
		}
		return true, nil
	}
	return false, s.refreshTrialAuthorization(ctx, &r, gateway, p, row, notifiedToken)
}

// runTrialAuthorizationMaintenance looks up attempts whose outcome was not
// recorded (closed browser, lost response, delayed notification) and retries
// cancels that did not go through.
func (s *CheckoutService) runTrialAuthorizationMaintenance(ctx context.Context, limit int, result *MaintenanceResult) error {
	if limit > 20 {
		limit = 20
	}
	for i := 0; i < limit; i++ {
		var id string
		err := s.db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM trial_card_authorizations WHERE status IN ('charging','pending') AND updated_at<NOW()-INTERVAL '2 minutes'
 ORDER BY updated_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE trial_card_authorizations t SET updated_at=NOW() FROM candidate c WHERE t.id=c.id RETURNING t.id`).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		result.SessionsChecked++
		if err = s.maintainTrialAuthorization(ctx, id, false); err != nil {
			result.Failures++
			slog.Warn("midtrans_trial_authorization_check_failed", "id", id, "error", err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	for i := 0; i < limit; i++ {
		var id string
		// Lease the row for five minutes; the cancel attempt sets the real
		// next time.
		err := s.db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM trial_card_authorizations WHERE cancel_status IN ('pending','review') AND next_cancel_at<=NOW()
 ORDER BY next_cancel_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE trial_card_authorizations t SET next_cancel_at=NOW()+INTERVAL '5 minutes' FROM candidate c WHERE t.id=c.id RETURNING t.id`).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if err = s.maintainTrialAuthorization(ctx, id, true); err != nil {
			result.Failures++
			slog.Warn("midtrans_trial_authorization_cancel_failed", "id", id, "error", err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return s.db.GetContext(ctx, &result.TrialCancelReview, `SELECT count(*) FROM trial_card_authorizations WHERE cancel_status='review'`)
}

func (s *CheckoutService) maintainTrialAuthorization(ctx context.Context, id string, cancel bool) error {
	row, err := s.trialAuthorization(ctx, `WHERE id=$1`, id)
	if err != nil || row == nil {
		return err
	}
	var r trialCardRecord
	if err = s.db.GetContext(ctx, &r, trialCardSelect+` WHERE t.id=$1 AND t.business_id=$2`, row.SessionID, row.BusinessID); err != nil {
		return err
	}
	gateway, p, err := s.midtransTrialGateway(ctx, &r)
	if err != nil {
		// The keys this order was made with are gone: a person must check it
		// in the Midtrans dashboard.
		_, uerr := s.db.ExecContext(ctx, `UPDATE trial_card_authorizations SET
 status=CASE WHEN status IN ('charging','pending') THEN 'failed' ELSE status END,
 failure_reason=CASE WHEN status IN ('charging','pending') THEN COALESCE(failure_reason,'gateway_changed') ELSE failure_reason END,
 cancel_status=CASE WHEN cancel_status IN ('cancelled','released') THEN cancel_status ELSE 'review' END,
 cancel_error='gateway_changed',next_cancel_at=CASE WHEN cancel_status IN ('cancelled','released') THEN next_cancel_at ELSE NOW()+INTERVAL '1 day' END,
 updated_at=NOW() WHERE id=$1`, row.ID)
		if uerr != nil {
			return uerr
		}
		return err
	}
	if !cancel {
		return s.refreshTrialAuthorization(ctx, &r, gateway, p, row, "")
	}
	_, err = s.cancelTrialAuthorization(ctx, p, row.ID)
	return err
}
