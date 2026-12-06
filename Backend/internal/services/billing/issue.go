package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"pay-langgan/internal/models"
	billingrepo "pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/utils"
)

type charge struct {
	Kind     string `db:"kind"`
	Name     string `db:"name"`
	Quantity int64  `db:"quantity"`
	Cents    int64  `db:"cents"`
	Cycle    string `db:"cycle"`
	// LinkID is the subscription_coupons row of a discount (empty otherwise).
	LinkID string `db:"link_id"`
}

// QuoteCharge and PriceQuote share invoice rounding and discount rules with checkout previews.
type QuoteCharge = charge

func PriceQuote(charges []QuoteCharge, cycle string) ([]int64, int64, error) {
	return priceCharges(charges, cycle)
}

const maxInvoiceCents int64 = 999999999999 // NUMERIC(12,2)

// priceCharges works in hundredths, avoiding floating-point discount rounding.
// Discounts apply sequentially to the remaining balance in coupon ID order.
// A percentage discount is rounded to whole rupiah (half up), so invoices of
// whole-rupiah prices stay whole and checkout (whole rupiah only) accepts them.
func priceCharges(charges []charge, cycle string) ([]int64, int64, error) {
	subtotals := make([]int64, len(charges))
	var total int64
	for i, c := range charges {
		if c.Cents < 0 || c.Cents > maxInvoiceCents || c.Quantity < 1 {
			return nil, 0, fmt.Errorf("invalid charge %q", c.Name)
		}
		switch c.Kind {
		case "plan", "add_on":
			if c.Cycle != cycle {
				return nil, 0, fmt.Errorf("billing cycle mismatch for %q", c.Name)
			}
			if c.Cents > 0 && c.Quantity > (maxInvoiceCents-total)/c.Cents {
				return nil, 0, fmt.Errorf("invoice amount exceeds storage limit")
			}
			subtotals[i] = c.Cents * c.Quantity
		case "percentage", "fixed":
			discount := c.Cents
			if c.Kind == "percentage" {
				if c.Cents > 10000 {
					return nil, 0, fmt.Errorf("percentage exceeds 100")
				}
				// total is in hundredths of a rupiah and c.Cents in hundredths of a
				// percent: total*c.Cents/1e6 is the discount in rupiah.
				discount = (total*c.Cents + 500000) / 1000000 * 100
			}
			if discount > total {
				discount = total
			}
			subtotals[i] = -discount
		default:
			return nil, 0, fmt.Errorf("unknown charge type %q", c.Kind)
		}
		total += subtotals[i]
	}
	return subtotals, total, nil
}

// IssueInvoice must run in the transaction owning the subscription row lock
// (or the transaction creating that subscription). The snapshot uses one query.
func IssueInvoice(tx *sqlx.Tx, repo *billingrepo.InvoiceRepository, subscriptionID string, start, end time.Time, cycle string, initial bool) (*models.Invoice, error) {
	return IssueInvoiceContext(context.Background(), tx, repo, subscriptionID, start, end, cycle, initial)
}

func IssueInvoiceContext(ctx context.Context, tx *sqlx.Tx, repo *billingrepo.InvoiceRepository, subscriptionID string, start, end time.Time, cycle string, initial bool) (*models.Invoice, error) {
	return issueInvoice(ctx, tx, repo, subscriptionID, start, end, cycle, initial, true)
}

// IssueInvoiceWithoutEmail is IssueInvoiceContext without the automatic
// invoice email. Orders placed by anonymous website visitors use it, so a
// stranger's address is not mailed just because someone typed it in; the
// email follows once the checkout is opened (QueueDeferredInvoiceEmail).
func IssueInvoiceWithoutEmail(ctx context.Context, tx *sqlx.Tx, repo *billingrepo.InvoiceRepository, subscriptionID string, start, end time.Time, cycle string, initial bool) (*models.Invoice, error) {
	return issueInvoice(ctx, tx, repo, subscriptionID, start, end, cycle, initial, false)
}

// QueueDeferredInvoiceEmail queues the automatic email of an invoice issued
// by IssueInvoiceWithoutEmail, once: an invoice that already has an email,
// in whatever state, is left alone. The business's auto-send setting still
// applies.
func QueueDeferredInvoiceEmail(ctx context.Context, tx *sqlx.Tx, invoiceID string) error {
	var exists bool
	if err := tx.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1)`, invoiceID); err != nil || exists {
		return err
	}
	return queueInvoiceEmail(ctx, tx, invoiceID, false)
}

func issueInvoice(ctx context.Context, tx *sqlx.Tx, repo *billingrepo.InvoiceRepository, subscriptionID string, start, end time.Time, cycle string, initial, email bool) (*models.Invoice, error) {
	if !end.After(start) {
		return nil, fmt.Errorf("invalid invoice period")
	}
	var charges []charge
	err := tx.SelectContext(ctx, &charges, `
 WITH owner AS (
  SELECT s.id, s.plan_id, c.business_id FROM subscriptions s
  JOIN customers c ON c.id = s.customer_id WHERE s.id = $1
 ), charges AS (
  SELECT 0 AS position, p.created_at AS created, p.id AS ordering, 'plan' AS kind, p.name, 1::bigint AS quantity,
   (p.price*100)::bigint AS cents, p.billing_cycle AS cycle, '' AS link_id
  FROM owner o JOIN plans p ON p.id = o.plan_id
  UNION ALL
  SELECT 1, a.created_at, a.id, 'add_on', a.name, sa.quantity::bigint, (a.price*100)::bigint, a.billing_cycle, ''
  FROM owner o JOIN subscription_add_ons sa ON sa.subscription_id = o.id JOIN add_ons a ON a.id = sa.add_on_id
  UNION ALL
  SELECT 2, c.created_at, c.id, c.discount_type, 'Coupon ' || c.code, 1::bigint, (c.discount_value*100)::bigint, '', sc.id::text
  FROM owner o JOIN subscription_coupons sc ON sc.subscription_id = o.id
  JOIN coupons c ON c.id = sc.coupon_id AND c.business_id = o.business_id
  WHERE ($3 OR sc.applied_at <= $2)
   AND (sc.expired_at IS NULL OR sc.expired_at > $2)
   AND (c.expires_at IS NULL OR c.expires_at > $2)
   -- Duration: discounted invoices left on this subscription, or this very
   -- period already took one (issued again).
   AND (sc.remaining_cycles IS NULL OR sc.remaining_cycles > 0 OR sc.last_period_start = $2)
 ) SELECT kind, name, quantity, cents, cycle, link_id FROM charges ORDER BY position, created, ordering`, subscriptionID, start, initial)
	if err != nil {
		return nil, fmt.Errorf("load invoice snapshot: %w", err)
	}
	if len(charges) == 0 || charges[0].Kind != "plan" {
		return nil, fmt.Errorf("missing subscription plan")
	}
	// The subscription fixes the base plan's cadence at registration. Add-ons
	// must match it; changing a catalog cycle cannot silently reschedule billing.
	charges[0].Cycle = cycle
	subtotals, total, err := priceCharges(charges, cycle)
	if err != nil {
		return nil, err
	}
	invoice := &models.Invoice{SubscriptionID: subscriptionID, InvoiceNumber: utils.GenerateInvoiceNumber(), Amount: float64(total) / 100, Status: "pending", DueDate: &start, PeriodStart: &start, PeriodEnd: &end}
	if total == 0 {
		invoice.Status = "paid"
	}
	if err := repo.CreateContext(ctx, tx, invoice); err != nil {
		return nil, err
	}
	if err := useDiscountCycles(ctx, tx, charges, start); err != nil {
		return nil, err
	}
	for i, c := range charges {
		kind := c.Kind
		unit := c.Cents
		if kind == "percentage" || kind == "fixed" {
			kind = "discount"
			unit = subtotals[i]
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO invoice_items (invoice_id, item_type, description, quantity, unit_price, subtotal, position)
    VALUES ($1,$2,$3,$4,$5::numeric/100,$6::numeric/100,$7)`, invoice.ID, kind, c.Name, c.Quantity, unit, subtotals[i], i)
		if err != nil {
			return nil, fmt.Errorf("save invoice snapshot: %w", err)
		}
	}
	if total == 0 {
		if err := tx.QueryRowContext(ctx, `UPDATE invoices SET paid_at = (NOW() AT TIME ZONE 'UTC') WHERE id = $1 RETURNING paid_at`, invoice.ID).Scan(&invoice.PaidAt); err != nil {
			return nil, err
		}
	}
	if total > 0 && email {
		if err := queueInvoiceEmail(ctx, tx, invoice.ID, false); err != nil {
			return nil, fmt.Errorf("queue invoice email: %w", err)
		}
	}
	if total == 0 {
		if err := ActivatePaidSubscription(ctx, tx, invoice.ID); err != nil {
			return nil, err
		}
		if err := QueuePaymentConfirmation(ctx, tx, invoice.ID); err != nil {
			return nil, err
		}
	}
	return invoice, nil
}

// useDiscountCycles takes one discounted invoice from each coupon on this
// invoice, in the issuing transaction. A period that already took one (the
// same period issued again) takes nothing more; forever coupons only record
// the period.
func useDiscountCycles(ctx context.Context, tx *sqlx.Tx, charges []charge, periodStart time.Time) error {
	for _, c := range charges {
		if c.LinkID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE subscription_coupons SET
 remaining_cycles = CASE WHEN remaining_cycles IS NULL OR last_period_start IS NOT DISTINCT FROM $2 THEN remaining_cycles ELSE remaining_cycles - 1 END,
 last_period_start = $2
 WHERE id = $1`, c.LinkID, periodStart); err != nil {
			return fmt.Errorf("use coupon duration: %w", err)
		}
	}
	return nil
}
