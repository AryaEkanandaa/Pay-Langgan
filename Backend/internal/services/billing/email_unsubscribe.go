package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"

	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/utils"
)

// Reminder emails carry a one-click unsubscribe link (RFC 8058). The token is
// the delivery id plus a truncated HMAC of it, so no token table is needed
// and a token cannot be forged or pointed at another delivery.

const unsubscribeMACSize = 16

func unsubscribeMAC(secret string, id uuid.UUID) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("paylanggan-unsubscribe-v1:"))
	mac.Write(id[:])
	return mac.Sum(nil)[:unsubscribeMACSize]
}

// UnsubscribeToken returns the token for a checkout email delivery.
func UnsubscribeToken(secret, deliveryID string) (string, bool) {
	id, err := uuid.Parse(deliveryID)
	if err != nil || secret == "" {
		return "", false
	}
	raw := append(id[:], unsubscribeMAC(secret, id)...)
	return base64.RawURLEncoding.EncodeToString(raw), true
}

// ParseUnsubscribeToken verifies a token and returns the delivery id.
func ParseUnsubscribeToken(secret, token string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 16+unsubscribeMACSize || secret == "" {
		return "", false
	}
	id, err := uuid.FromBytes(raw[:16])
	if err != nil || !hmac.Equal(raw[16:], unsubscribeMAC(secret, id)) {
		return "", false
	}
	return id.String(), true
}

// UnsubscribeURL is the public unsubscribe address for a reminder delivery,
// or "" when it cannot be built (the mailer only sends https links).
func UnsubscribeURL(cfg *config.Config, deliveryID string) string {
	token, ok := UnsubscribeToken(cfg.JWTSecret, deliveryID)
	base := strings.TrimRight(cfg.APIPublicURL, "/")
	if !ok || base == "" {
		return ""
	}
	return base + "/api/v1/email-unsubscribe/" + token
}

// UnsubscribeTarget describes who a reminder unsubscribe link belongs to.
type UnsubscribeTarget struct {
	BusinessID string `db:"business_id"`
	CustomerID string `db:"customer_id"`
	Business   string `db:"business_name"`
	Recipient  string `db:"recipient"`
	OptedOut   bool   `db:"opted_out"`
}

// The public route runs in the tenant pool the router chose for this
// delivery id, so RLS already limits rows to that business; the query also
// ties the customer to the delivery's business explicitly.
const unsubscribeTargetQuery = `SELECT e.business_id,s.customer_id,e.business_name,e.recipient,c.reminder_opt_out_at IS NOT NULL AS opted_out
 FROM checkout_email_deliveries e JOIN subscriptions s ON s.id=e.subscription_id JOIN customers c ON c.id=s.customer_id
 WHERE e.id=$1 AND c.business_id=e.business_id AND e.event_type IN ('trial_ending','invoice_due')`

// ReminderUnsubscribeTarget looks up the customer of a reminder delivery.
func (s *InvoiceService) ReminderUnsubscribeTarget(ctx context.Context, deliveryID string) (UnsubscribeTarget, error) {
	var target UnsubscribeTarget
	err := s.db.GetContext(ctx, &target, unsubscribeTargetQuery, deliveryID)
	if errors.Is(err, sql.ErrNoRows) {
		return target, utils.ErrNotFound
	}
	return target, err
}

// UnsubscribeReminders stops trial and invoice-due reminders for the
// customer of a reminder delivery and cancels the ones still queued.
// Invoices, receipts and payment notices are not affected. Repeating it is
// harmless.
func (s *InvoiceService) UnsubscribeReminders(ctx context.Context, deliveryID string) (UnsubscribeTarget, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return UnsubscribeTarget{}, err
	}
	defer tx.Rollback()
	var target UnsubscribeTarget
	err = tx.GetContext(ctx, &target, unsubscribeTargetQuery+` FOR UPDATE OF c`, deliveryID)
	if errors.Is(err, sql.ErrNoRows) {
		return target, utils.ErrNotFound
	}
	if err != nil {
		return target, err
	}
	if target.OptedOut {
		return target, nil
	}
	businessID := target.BusinessID
	if _, err = tx.ExecContext(ctx, `UPDATE customers SET reminder_opt_out_at=NOW() WHERE id=$1 AND business_id=$2`, target.CustomerID, businessID); err != nil {
		return target, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE checkout_email_deliveries SET status='cancelled',last_error='customer_unsubscribed'
 WHERE business_id=$1 AND status='queued' AND event_type IN ('trial_ending','invoice_due')
 AND subscription_id IN (SELECT id FROM subscriptions WHERE customer_id=$2)`, businessID, target.CustomerID); err != nil {
		return target, err
	}
	entry := audit.Entry(businessID, "", "customer_unsubscribed_reminders", "customer", target.CustomerID, nil, models.JSONMap{"delivery_id": deliveryID})
	if err = audit.Record(ctx, tx, entry); err != nil {
		return target, err
	}
	if err = tx.Commit(); err != nil {
		return target, err
	}
	target.OptedOut = true
	return target, nil
}

// MaskEmail hides most of the local part: "arya@example.com" -> "a***@example.com".
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return "***"
	}
	return email[:1] + "***" + email[at:]
}
