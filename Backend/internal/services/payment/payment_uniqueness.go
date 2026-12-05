package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	paymentrepo "pay-langgan/internal/repositories/payment"
	"pay-langgan/internal/utils"
)

// recordMidtransSuccess records a settled Midtrans transaction for a checkout
// that has no payment row yet. A Midtrans transaction is one payment: if it is
// already recorded for this invoice that row is completed and reused, and if it
// is recorded for another invoice nothing is written. The caller holds the
// invoice lock. This works with and without the unique index of migration 63.
func recordMidtransSuccess(ctx context.Context, tx *sqlx.Tx, invoiceID, transactionID string, amount float64) (string, error) {
	var existing struct {
		ID        string `db:"id"`
		InvoiceID string `db:"invoice_id"`
	}
	err := tx.GetContext(ctx, &existing, `SELECT id,invoice_id FROM payments WHERE provider='midtrans' AND provider_transaction_id=$1
 ORDER BY created_at,id LIMIT 1 FOR UPDATE`, transactionID)
	switch {
	case err == nil && existing.InvoiceID != invoiceID:
		return "", fmt.Errorf("%w: Midtrans transaction is already recorded for another invoice", utils.ErrConflict)
	case err == nil:
		if _, err = tx.ExecContext(ctx, `UPDATE payments SET status='success',paid_at=COALESCE(paid_at,(NOW() AT TIME ZONE 'UTC')) WHERE id=$1`, existing.ID); err != nil {
			return "", fmt.Errorf("complete recorded Midtrans payment: %w", err)
		}
		return existing.ID, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("find recorded Midtrans payment: %w", err)
	}
	var paymentID string
	if err = tx.QueryRowContext(ctx, `INSERT INTO payments(invoice_id,provider,provider_transaction_id,amount,status,paid_at,created_at)
 VALUES($1,'midtrans',$2,$3,'success',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')) RETURNING id`, invoiceID, transactionID, amount).Scan(&paymentID); err != nil {
		return "", paymentrepo.PaymentWriteError("record Midtrans payment", err)
	}
	return paymentID, nil
}
