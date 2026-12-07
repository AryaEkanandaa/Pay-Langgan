package payment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// GatewayInFlight counts the payments a business has open at its gateway.
// While any is open, the gateway cannot be changed or removed: its outcome
// would arrive (or be polled) with credentials that no longer exist.
type GatewayInFlight struct {
	Checkouts  int `db:"checkouts"`
	TrialCards int `db:"trial_cards"`
	Autopay    int `db:"autopay"`
}

func (w GatewayInFlight) any() bool { return w.Checkouts+w.TrialCards+w.Autopay > 0 }

// Describe lists the open payments for the admin, in Indonesian.
func (w GatewayInFlight) Describe() string {
	var parts []string
	if w.Checkouts > 0 {
		parts = append(parts, fmt.Sprintf("%d checkout pelanggan yang sedang dibayar", w.Checkouts))
	}
	if w.TrialCards > 0 {
		parts = append(parts, fmt.Sprintf("%d pendaftaran kartu untuk trial", w.TrialCards))
	}
	if w.Autopay > 0 {
		parts = append(parts, fmt.Sprintf("%d debit otomatis yang belum selesai atau perlu ditinjau", w.Autopay))
	}
	return strings.Join(parts, ", ")
}

// ErrGatewayBusy is returned (wrapped in utils.ErrConflict) by Save and Delete.
type ErrGatewayBusy struct {
	Action string
	Work   GatewayInFlight
}

func (e *ErrGatewayBusy) Error() string {
	return fmt.Sprintf("Gateway pembayaran belum bisa %s karena masih ada %s. Tunggu sampai semuanya selesai, kedaluwarsa, atau dibatalkan, lalu coba lagi. Debit otomatis yang perlu ditinjau diselesaikan di halaman Pembayaran.",
		e.Action, e.Work.Describe())
}

func (e *ErrGatewayBusy) Unwrap() error { return utils.ErrConflict }

// ErrCredentialsRejected means the provider refused the key being saved.
type ErrCredentialsRejected struct{ Provider string }

func (e *ErrCredentialsRejected) Error() string {
	name := "Xendit"
	if e.Provider == "midtrans" {
		name = "Midtrans"
	}
	return fmt.Sprintf("%s menolak kredensial ini. Periksa kembali key yang dimasukkan dan mode sandbox atau production-nya.", name)
}

func (e *ErrCredentialsRejected) Unwrap() error { return utils.ErrBadRequest }

func gatewayInFlight(ctx context.Context, tx *sqlx.Tx, businessID string) (GatewayInFlight, error) {
	var work GatewayInFlight
	err := tx.GetContext(ctx, &work, `SELECT
 (SELECT COUNT(*) FROM checkout_sessions WHERE business_id=$1 AND status IN ('creating','active')) AS checkouts,
 (SELECT COUNT(*) FROM trial_card_sessions WHERE business_id=$1 AND status IN ('creating','active')) AS trial_cards,
 (SELECT COUNT(*) FROM autopay_charges ac JOIN invoices i ON i.id=ac.invoice_id JOIN subscriptions s ON s.id=i.subscription_id
   JOIN customers c ON c.id=s.customer_id WHERE c.business_id=$1 AND ac.status IN ('creating','pending','review_required')) AS autopay`, businessID)
	if err != nil {
		return work, fmt.Errorf("count open gateway payments: %w", err)
	}
	return work, nil
}

// CredentialCheck is the outcome of a read-only call made with new credentials.
type CredentialCheck int

const (
	// CredentialsUnchecked: the provider could not be reached or answered
	// something unexpected. The gateway is saved without verified_at.
	CredentialsUnchecked CredentialCheck = iota
	// CredentialsVerified: the provider accepted the key.
	CredentialsVerified
	// CredentialsRejected: the provider refused the key (HTTP 401).
	CredentialsRejected
)

// CredentialVerifier makes one read-only, authenticated request with the
// credentials being saved.
type CredentialVerifier func(context.Context, BusinessGatewayInput) CredentialCheck

func (s *BusinessGatewayService) SetCredentialVerifier(verify CredentialVerifier) {
	s.verify = verify
}

// verifyWithProvider calls the live Xendit and Midtrans APIs.
var verifyWithProvider = ProviderCredentialVerifier("https://api.xendit.co", "https://api.sandbox.midtrans.com", "https://api.midtrans.com")

// ProviderCredentialVerifier looks up an order or session that cannot exist.
// A valid key gets "not found" (404); an invalid key gets 401. Nothing is
// created at the provider.
func ProviderCredentialVerifier(xenditBase, midtransSandbox, midtransProduction string) CredentialVerifier {
	return func(ctx context.Context, input BusinessGatewayInput) CredentialCheck {
		return verifyCredentials(ctx, input, xenditBase, midtransSandbox, midtransProduction)
	}
}

func verifyCredentials(ctx context.Context, input BusinessGatewayInput, xenditBase, midtransSandbox, midtransProduction string) CredentialCheck {
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return CredentialsUnchecked
	}
	probe := "paylanggan_verify_" + hex.EncodeToString(random)
	var status int
	switch input.Provider {
	case "xendit":
		// Xendit validates the session ID before looking it up: it must look like
		// "ps-" plus 24 hex characters (27 in total), or the answer is a 400
		// validation error instead of the 404 that proves the key works.
		probe = xenditProbeSessionID(random)
		client, err := provider.NewXenditProvider(input.XenditSecretKey, input.XenditCallbackToken, xenditBase, false)
		if err != nil {
			return CredentialsUnchecked
		}
		_, err = client.GetCardSession(ctx, probe, probe)
		var apiErr *provider.XenditAPIError
		if !errors.As(err, &apiErr) {
			return CredentialsUnchecked
		}
		status = apiErr.StatusCode
	case "midtrans":
		origin := midtransSandbox
		if input.Environment == "production" {
			origin = midtransProduction
		}
		_, err := provider.NewMidtransProvider(input.MidtransServerKey, input.MidtransClientKey, origin, false).GetCardTransaction(ctx, probe)
		var apiErr *provider.MidtransAPIError
		if !errors.As(err, &apiErr) {
			return CredentialsUnchecked
		}
		status = apiErr.StatusCode
	default:
		return CredentialsUnchecked
	}
	switch status {
	case 404:
		return CredentialsVerified
	case 401:
		return CredentialsRejected
	}
	return CredentialsUnchecked
}

// xenditProbeSessionID builds a session ID Xendit accepts but will never have
// issued: "ps-" followed by 24 hex characters from 12 random bytes.
func xenditProbeSessionID(random []byte) string {
	return "ps-" + hex.EncodeToString(random[:12])
}
