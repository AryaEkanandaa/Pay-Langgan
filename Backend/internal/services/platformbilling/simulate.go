package platformbilling

import (
	"context"
	"database/sql"
	"fmt"

	"pay-langgan/internal/utils"
)

// EnableSimulation turns on SimulatePayment. Call it only when the Xendit
// provider is the mock one and APP_ENV is not production: with the mock the
// card form cannot load, so this is the only way to finish a checkout locally.
func (s *Service) EnableSimulation() { s.simulate = true }

// Simulating reports whether SimulatePayment is available.
func (s *Service) Simulating() bool { return s.simulate }

// SimulatePayment completes the business's active platform checkout as if
// Xendit had sent a payment_session.completed webhook. It goes through the
// same applySessionEvent path as a real webhook, so the invoice, subscription
// and session end up exactly as after a real payment.
func (s *Service) SimulatePayment(ctx context.Context, businessID string) error {
	if !s.simulate {
		return utils.ErrNotFound
	}
	var row struct {
		ReferenceID string `db:"reference_id"`
		SessionID   string `db:"provider_session_id"`
		Amount      int64  `db:"amount"`
	}
	err := s.db.GetContext(ctx, &row, `SELECT cs.reference_id,cs.provider_session_id,i.amount
 FROM platform_checkout_sessions cs JOIN platform_invoices i ON i.id=cs.invoice_id
 WHERE i.business_id=$1 AND i.status='pending' AND cs.status='active'
 AND cs.provider_session_id IS NOT NULL ORDER BY cs.created_at DESC, cs.id DESC LIMIT 1`, businessID)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: tidak ada checkout aktif", utils.ErrNotFound)
	}
	if err != nil {
		return err
	}
	var event sessionEvent
	event.Event = "payment_session.completed"
	event.Data.PaymentSessionID = row.SessionID
	event.Data.ReferenceID = row.ReferenceID
	event.Data.Status = "COMPLETED"
	event.Data.Currency = "IDR"
	event.Data.Amount = row.Amount
	event.Data.PaymentID = "sim_" + row.ReferenceID
	return s.applySessionEvent(ctx, event)
}
