package payment

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Fallback for Midtrans accounts without pre-authorization.
//
// The preferred check holds a small amount on the card (an authorization the
// server verifies). Many Midtrans accounts have no acquiring setup (MID/TID)
// for authorizations, and Midtrans refuses them before any card is processed
// with "No MID/TID for this transaction". For those sessions only, the card
// is registered with Midtrans' Register Card instead: the browser SDK returns
// a saved token without charging the card.
//
// Register Card gives the server no way to confirm the token, so the trial is
// stored with verification level "registered" instead of "provider_confirmed".
// The worst case is a trial started without a usable card: the first debit
// after the trial fails and the subscription falls past due. A Midtrans token
// only works for the merchant account that created it.
//
// The fallback opens only after the server itself saw Midtrans refuse an
// authorization for this session, so an account that supports authorizations
// can never be pushed onto the weaker path from the browser.

const (
	trialAuthorizeUnsupportedReason = "authorize_unsupported"
	midtransTrialRegisterRequired   = "register_required"
)

// midtransAuthorizeUnsupported reports Midtrans refusing an authorization
// because the merchant account has no acquiring setup for it.
func midtransAuthorizeUnsupported(err *provider.MidtransAPIError) bool {
	return err != nil && err.StatusCode == 402 && strings.Contains(strings.ToLower(err.Message), "no mid/tid")
}

func (s *CheckoutService) trialAuthorizeUnsupported(ctx context.Context, q sqlx.QueryerContext, r *trialCardRecord) (bool, error) {
	var unsupported bool
	err := sqlx.GetContext(ctx, q, &unsupported, `SELECT EXISTS(SELECT 1 FROM trial_card_authorizations
 WHERE trial_card_session_id=$1 AND business_id=$2 AND status='failed' AND failure_reason=$3)`, r.ID, r.BusinessID, trialAuthorizeUnsupportedReason)
	return unsupported, err
}

type MidtransTrialRegistration struct {
	SavedTokenID  string `json:"saved_token_id"`
	TransactionID string `json:"transaction_id"`
}

var midtransRegistrationID = regexp.MustCompile(`^[a-fA-F0-9-]{32,36}$`)

// RegisterMidtransTrialCard stores the Register Card receipt for a session
// whose authorization Midtrans refused as unsupported.
func (s *CheckoutService) RegisterMidtransTrialCard(ctx context.Context, token string, req MidtransTrialRegistration) (*models.PublicCheckoutResponse, error) {
	if !midtransSavedToken.MatchString(req.SavedTokenID) || !strings.ContainsAny(req.SavedTokenID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_-") || !midtransRegistrationID.MatchString(req.TransactionID) {
		return nil, utils.ErrBadRequest
	}
	r, err := s.trialRecord(ctx, token)
	if err != nil {
		return nil, err
	}
	if r.Provider != "midtrans" {
		return nil, utils.ErrConflict
	}
	if r.Status == "completed" {
		return s.getTrialCard(ctx, token)
	}
	if r.Status != "active" || !r.Expires.After(time.Now()) {
		return nil, fmt.Errorf("%w: mulai pendaftaran kartu dan berikan persetujuan terlebih dahulu", utils.ErrConflict)
	}
	if !trialAutopayEligible(r) {
		return nil, fmt.Errorf("%w: nilai tagihan setelah trial belum memenuhi batas debit otomatis kartu", utils.ErrBadRequest)
	}
	if _, _, err = s.midtransTrialGateway(ctx, r); err != nil {
		return nil, err
	}
	if err = s.completeTrialCard(ctx, r, req.SavedTokenID, "registered", req.TransactionID); err != nil {
		return nil, err
	}
	return s.getTrialCard(ctx, token)
}
