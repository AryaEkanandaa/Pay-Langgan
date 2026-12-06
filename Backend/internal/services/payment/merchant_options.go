package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"pay-langgan/internal/models"
	billing "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

type CheckoutAddOn struct {
	AddOnID  string `json:"add_on_id"`
	Quantity int    `json:"quantity"`
}

type CheckoutAddOnOption struct {
	ID    string  `db:"id" json:"id"`
	Name  string  `db:"name" json:"name"`
	Price float64 `db:"price" json:"price"`
	// Attachment is mandatory, recommended or optional. Mandatory add-ons are
	// always charged; the checkout shows them as included.
	Attachment string `db:"attachment" json:"attachment"`
}

// withMandatoryAddOns adds every mandatory add-on of the product (same cycle,
// not archived) that the buyer did not choose, with quantity 1.
func withMandatoryAddOns(ctx context.Context, db sqlx.QueryerContext, productID, cycle string, options []CheckoutAddOn) ([]CheckoutAddOn, error) {
	var ids []string
	err := sqlx.SelectContext(ctx, db, &ids, `SELECT a.id FROM product_add_ons pa JOIN add_ons a ON a.id=pa.add_on_id
 WHERE pa.product_id=$1 AND pa.attachment='mandatory' AND a.billing_cycle=$2 AND a.archived_at IS NULL AND a.approval_status='approved' ORDER BY a.created_at, a.id`, productID, cycle)
	if err != nil {
		return nil, err
	}
	chosen := map[string]bool{}
	for _, item := range options {
		chosen[item.AddOnID] = true
	}
	result := append([]CheckoutAddOn{}, options...)
	for _, id := range ids {
		if !chosen[id] {
			result = append(result, CheckoutAddOn{AddOnID: id, Quantity: 1})
		}
	}
	return result, nil
}

type checkoutCatalogPlan struct {
	ProductID    string  `db:"product_id"`
	Name         string  `db:"name"`
	Price        float64 `db:"price"`
	BillingCycle string  `db:"billing_cycle"`
	TrialDays    int     `db:"trial_days"`
}

// ErrCouponUnavailable is the one answer for a coupon code that does not
// exist, waits for admin approval, has expired or is used up, so public pages cannot tell which codes
// a business has.
var ErrCouponUnavailable = fmt.Errorf("%w: kode kupon tidak dapat digunakan", utils.ErrBadRequest)

func validateCheckoutOptions(addOns []CheckoutAddOn, coupon string) error {
	if len(addOns) > 20 || len(coupon) > 50 {
		return fmt.Errorf("%w: terlalu banyak add-on atau kode kupon terlalu panjang", utils.ErrBadRequest)
	}
	seen := map[string]bool{}
	for _, item := range addOns {
		if !utils.IsID(item.AddOnID) || item.Quantity < 1 || item.Quantity > 100 || seen[item.AddOnID] {
			return fmt.Errorf("%w: pilihan atau jumlah add-on tidak valid", utils.ErrBadRequest)
		}
		seen[item.AddOnID] = true
	}
	return nil
}

func moneyCents(value float64) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 200000000 {
		return 0, fmt.Errorf("%w: harga tidak didukung", utils.ErrBadRequest)
	}
	return int64(math.Round(value * 100)), nil
}

// quoteCheckout reads prices from the tenant's catalog, never from browser amounts.
// A transaction is used during creation so coupon quota and invoice are committed together.
func quoteCheckout(ctx context.Context, db sqlx.ExtContext, business string, plan checkoutCatalogPlan, options []CheckoutAddOn, coupon string, lock bool) ([]models.SubscriptionPreviewItem, float64, string, error) {
	if err := validateCheckoutOptions(options, coupon); err != nil {
		return nil, 0, "", err
	}
	cents, err := moneyCents(plan.Price)
	if err != nil {
		return nil, 0, "", err
	}
	charges := []billing.QuoteCharge{{Kind: "plan", Name: plan.Name, Quantity: 1, Cents: cents, Cycle: plan.BillingCycle}}
	for _, item := range options {
		var addon CheckoutAddOnOption
		query := `SELECT a.id,a.name,a.price,pa.attachment FROM add_ons a JOIN product_add_ons pa ON pa.add_on_id=a.id
 JOIN products pr ON pr.id=pa.product_id JOIN services sv ON sv.id=pr.service_id
 WHERE a.id=$1 AND pa.product_id=$2 AND a.billing_cycle=$3 AND sv.business_id=$4 AND pr.status='active'
 AND pr.archived_at IS NULL AND a.archived_at IS NULL AND a.approval_status='approved' AND (a.visible_in_checkout OR pa.attachment='mandatory')`
		if lock {
			query += " FOR SHARE OF a"
		}
		err := sqlx.GetContext(ctx, db, &addon, query, item.AddOnID, plan.ProductID, plan.BillingCycle, business)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, "", fmt.Errorf("%w: add-on tidak tersedia untuk paket ini", utils.ErrBadRequest)
		}
		if err != nil {
			return nil, 0, "", err
		}
		cents, err = moneyCents(addon.Price)
		if err != nil {
			return nil, 0, "", err
		}
		charges = append(charges, billing.QuoteCharge{Kind: "add_on", Name: addon.Name, Quantity: int64(item.Quantity), Cents: cents, Cycle: plan.BillingCycle})
	}
	couponID, couponDuration := "", ""
	var couponCycles *int
	if strings.TrimSpace(coupon) != "" {
		var c struct {
			ID      string     `db:"id"`
			Code    string     `db:"code"`
			Kind    string     `db:"discount_type"`
			Value   float64    `db:"discount_value"`
			Max     *int       `db:"max_usage"`
			Used    int        `db:"used_count"`
			Expires *time.Time `db:"expires_at"`
			// Duration is shown in the preview: how many invoices carry the discount.
			Duration string `db:"duration"`
			Cycles   *int   `db:"duration_cycles"`
		}
		query := `SELECT id,code,discount_type,discount_value,max_usage,used_count,expires_at,duration,duration_cycles FROM coupons
 WHERE business_id=$1 AND code=$2 AND approval_status='approved' AND deleted_at IS NULL`
		if lock {
			query += " FOR UPDATE"
		}
		err := sqlx.GetContext(ctx, db, &c, query, business, coupon)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, "", ErrCouponUnavailable
		}
		if err != nil {
			return nil, 0, "", err
		}
		if c.Expires != nil && !c.Expires.After(time.Now().UTC()) || c.Max != nil && c.Used >= *c.Max {
			return nil, 0, "", ErrCouponUnavailable
		}
		cents, err = moneyCents(c.Value)
		if err != nil {
			return nil, 0, "", err
		}
		charges = append(charges, billing.QuoteCharge{Kind: c.Kind, Name: "Coupon " + c.Code, Quantity: 1, Cents: cents})
		couponID = c.ID
		couponDuration, couponCycles = c.Duration, c.Cycles
	}
	subtotals, total, err := billing.PriceQuote(charges, plan.BillingCycle)
	if err != nil {
		return nil, 0, "", fmt.Errorf("%w: rincian harga tidak valid", utils.ErrBadRequest)
	}
	if total != 0 && (total < 500000 || total > 20000000000 || total%100 != 0) {
		return nil, 0, "", fmt.Errorf("%w: total pembayaran kartu harus Rp 5.000–Rp 200.000.000 dalam rupiah bulat", utils.ErrBadRequest)
	}
	items := make([]models.SubscriptionPreviewItem, 0, len(charges))
	for i, c := range charges {
		kind := c.Kind
		if kind == "percentage" || kind == "fixed" {
			kind = "discount"
		}
		item := models.SubscriptionPreviewItem{Type: kind, Name: c.Name, Quantity: int(c.Quantity), UnitPrice: float64(c.Cents) / 100, Subtotal: float64(subtotals[i]) / 100}
		if kind == "discount" {
			item.DiscountDuration, item.DiscountCycles = couponDuration, couponCycles
		}
		items = append(items, item)
	}
	return items, float64(total) / 100, couponID, nil
}
