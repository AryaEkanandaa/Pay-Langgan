package payment

import (
	"errors"
	"fmt"

	"github.com/lib/pq"

	"pay-langgan/internal/utils"
)

// Unique indexes from migration 63 that keep one payment from being recorded
// twice.
const (
	PendingPaymentIndex      = "uq_payments_invoice_pending"
	ProviderTransactionIndex = "uq_payments_provider_transaction"
)

// PaymentWriteError turns a violation of the payment uniqueness indexes into a
// utils.ErrConflict that says which rule was hit. Other errors are wrapped
// with op unchanged.
func PaymentWriteError(op string, err error) error {
	if err == nil {
		return nil
	}
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		switch pg.Constraint {
		case PendingPaymentIndex:
			return fmt.Errorf("%w: %s: invoice ini masih punya pembayaran yang sedang diproses", utils.ErrConflict, op)
		case ProviderTransactionIndex:
			return fmt.Errorf("%w: %s: provider transaction is already recorded on another payment", utils.ErrConflict, op)
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}
