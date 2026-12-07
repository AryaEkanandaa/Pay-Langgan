package subscription

import (
	"context"
	"errors"
	"fmt"

	"pay-langgan/internal/utils"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// PaymentInProgressError refuses a cancellation while money may still move
// for one of the subscription's unpaid invoices: voiding the invoice then
// could take a payment for a cancelled subscription.
type PaymentInProgressError struct{ Invoice string }

func (e *PaymentInProgressError) Error() string {
	return fmt.Sprintf("Ada pembayaran yang sedang diproses untuk invoice %s. Tunggu sampai pembayarannya selesai atau sesi pembayarannya berakhir, lalu batalkan langganan lagi.", e.Invoice)
}

func (e *PaymentInProgressError) Is(target error) bool { return target == utils.ErrConflict }

// IsPaymentInProgress reports whether err is a PaymentInProgressError.
func IsPaymentInProgress(err error) bool {
	var p *PaymentInProgressError
	return errors.As(err, &p)
}

// VoidOpenInvoices cancels the unpaid invoices of a subscription that is
// being cancelled in tx, so they can no longer be paid or marked paid and no
// longer count as outstanding. Queued invoice and reminder emails and local
// checkout links that never reached a provider end with them. When the
// subscription never became active (wasPending) its coupon uses are given
// back, like an abandoned embed order. Paid invoices are left alone.
//
// It returns the cancelled invoice numbers, or a PaymentInProgressError when
// a payment, provider checkout or automatic charge is still open for one of
// them; the caller then rolls the whole cancellation back.
func VoidOpenInvoices(ctx context.Context, tx *sqlx.Tx, subscriptionID string, wasPending bool) ([]string, error) {
	var open []struct {
		ID     string `db:"id"`
		Number string `db:"invoice_number"`
	}
	if err := tx.SelectContext(ctx, &open, `SELECT id, invoice_number FROM invoices
		WHERE subscription_id = $1 AND status = 'pending' ORDER BY created_at, id FOR UPDATE`, subscriptionID); err != nil {
		return nil, fmt.Errorf("lock unpaid invoices: %w", err)
	}
	if wasPending {
		if _, err := tx.ExecContext(ctx, `UPDATE coupons c SET used_count = GREATEST(0, c.used_count - q.uses)
			FROM (SELECT coupon_id, count(*)::int AS uses FROM subscription_coupons WHERE subscription_id = $1 GROUP BY coupon_id) q
			WHERE c.id = q.coupon_id`, subscriptionID); err != nil {
			return nil, fmt.Errorf("release coupon uses: %w", err)
		}
	}
	if len(open) == 0 {
		return nil, nil
	}
	ids := make([]string, len(open))
	numbers := make([]string, len(open))
	for i, inv := range open {
		ids[i], numbers[i] = inv.ID, inv.Number
	}

	// A provider session in progress stays in progress until reconciliation
	// confirms its outcome (see checkoutstate); a pending payment row exists
	// exactly while a provider session or charge is open.
	var busy []string
	if err := tx.SelectContext(ctx, &busy, `SELECT i.invoice_number FROM invoices i WHERE i.id = ANY($1::uuid[]) AND (
		EXISTS (SELECT 1 FROM payments p WHERE p.invoice_id = i.id AND p.status = 'pending')
		OR EXISTS (SELECT 1 FROM checkout_sessions cs WHERE cs.invoice_id = i.id AND cs.status IN ('creating', 'active'))
		OR EXISTS (SELECT 1 FROM autopay_charges a WHERE a.invoice_id = i.id AND a.status IN ('creating', 'pending', 'review_required')))
		ORDER BY i.created_at, i.id LIMIT 1`, pq.Array(ids)); err != nil {
		return nil, fmt.Errorf("check payments in progress: %w", err)
	}
	if len(busy) > 0 {
		return nil, &PaymentInProgressError{Invoice: busy[0]}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status = 'cancelled' WHERE id = ANY($1::uuid[]) AND status = 'pending'`, pq.Array(ids)); err != nil {
		return nil, fmt.Errorf("cancel unpaid invoices: %w", err)
	}
	// Links that never reached a provider hold no money; end them so the
	// public page shows the invoice as closed.
	if _, err := tx.ExecContext(ctx, `UPDATE checkout_sessions SET status = 'cancelled', expires_at = LEAST(expires_at, (NOW() AT TIME ZONE 'UTC')),
		updated_at = (NOW() AT TIME ZONE 'UTC') WHERE invoice_id = ANY($1::uuid[]) AND status IN ('created', 'failed')`, pq.Array(ids)); err != nil {
		return nil, fmt.Errorf("end checkout links: %w", err)
	}
	// An email already sending may still go out; queued ones must not
	// announce or remind about a cancelled invoice. They end like the worker
	// ends them, not as failed deliveries.
	if _, err := tx.ExecContext(ctx, `UPDATE email_deliveries SET status = 'cancelled', last_error = 'invoice_not_pending'
		WHERE invoice_id = ANY($1::uuid[]) AND event_type IN ('invoice_issued', 'invoice_due') AND status = 'queued'`, pq.Array(ids)); err != nil {
		return nil, fmt.Errorf("cancel queued invoice emails: %w", err)
	}
	return numbers, nil
}
