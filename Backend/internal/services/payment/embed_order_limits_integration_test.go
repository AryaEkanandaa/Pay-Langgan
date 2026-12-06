package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	billingrepo "pay-langgan/internal/repositories/billing"
	paymentrepo "pay-langgan/internal/repositories/payment"
	payment "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. Orders placed by anonymous visitors through
// paylanggan.js: deferred invoice email, unpaid order limit, uniform refusals
// and coupons given back when the checkout expires.
func TestEmbedOrderAbuseLimitsPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const biz = "b4e3c702-c7fa-595f-a950-3a764254372b"
	if _, err := db.Exec(`
 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('` + biz + `','active',NOW()+INTERVAL '1 month');
 UPDATE businesses SET meta='{"invoice":{"auto_send":true}}' WHERE id='` + biz + `';
 INSERT INTO coupons(id,business_id,code,discount_type,discount_value,max_usage,used_count) VALUES
  ('00000000-0000-4000-8000-000000000011','` + biz + `','SAVE10','percentage',10,10,0),
  ('00000000-0000-4000-8000-000000000012','` + biz + `','USEDUP','percentage',10,1,1),
  ('00000000-0000-4000-8000-000000000013','` + biz + `','OLD','percentage',10,NULL,0);
 UPDATE coupons SET expires_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day' WHERE code='OLD';
 INSERT INTO plans(id,product_id,name,price,billing_cycle,trial_days) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Trial Pro',100000,'monthly',7);`); err != nil {
		t.Fatal(err)
	}
	xendit, err := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	svc := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	site, err := svc.CreateEmbedSite(ctx, biz, payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var planPublic, trialPublic string
	if err = db.Get(&planPublic, `SELECT public_id FROM plans WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&trialPublic, `SELECT public_id FROM plans WHERE id='00000000-0000-4000-8000-000000000002'`); err != nil {
		t.Fatal(err)
	}
	order := func(requestID, email, plan, coupon string) (*payment.MerchantOrderResponse, error) {
		r := payment.EmbedOrderRequest{PlanPublicID: plan, RequestID: requestID, CouponCode: coupon}
		r.Customer.Name = "Visitor"
		r.Customer.Email = email
		r.Customer.Mobile = "+628123456789"
		return svc.CreateEmbedOrder(ctx, site.PublicID, "", r)
	}
	emails := func(invoiceID string) (n int) {
		t.Helper()
		if err := db.Get(&n, `SELECT COUNT(*) FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1`, invoiceID); err != nil {
			t.Fatal(err)
		}
		return n
	}
	token := func(o *payment.MerchantOrderResponse) string {
		t.Helper()
		i := strings.LastIndex(o.CheckoutURL, "/checkout/")
		if i < 0 {
			t.Fatalf("no checkout link: %+v", o)
		}
		return o.CheckoutURL[i+len("/checkout/"):]
	}

	// Coupon preview: every unusable code gets the same answer.
	var messages []string
	for _, code := range []string{"MISSING", "USEDUP", "OLD"} {
		_, err := svc.QuoteEmbedPlan(ctx, site.PublicID, planPublic, nil, code)
		if !errors.Is(err, payment.ErrCouponUnavailable) {
			t.Fatalf("coupon %s: %v", code, err)
		}
		messages = append(messages, err.Error())
	}
	if messages[0] != messages[1] || messages[1] != messages[2] {
		t.Fatalf("coupon answers differ: %q", messages)
	}
	if _, err = order("bad-coupon", "coupon@example.invalid", planPublic, "USEDUP"); !errors.Is(err, payment.ErrCouponUnavailable) {
		t.Fatalf("order with used-up coupon: %v", err)
	}

	// The invoice email is not sent when the order is created, only once
	// its checkout is opened, and only once.
	first, err := order("first", "visitor@example.invalid", planPublic, "SAVE10")
	if err != nil || first.InvoiceID == "" {
		t.Fatalf("first order: %+v %v", first, err)
	}
	if n := emails(first.InvoiceID); n != 0 {
		t.Fatalf("invoice email queued at order time: %d", n)
	}
	for i := 0; i < 2; i++ {
		if _, err = checkout.Get(ctx, token(first)); err != nil {
			t.Fatal(err)
		}
	}
	if n := emails(first.InvoiceID); n != 1 {
		t.Fatalf("invoice email after opening checkout: %d", n)
	}
	// Orders from the API key keep mailing at creation.
	api := payment.MerchantOrderRequest{ExternalOrderID: "api-order", PlanID: "00000000-0000-4000-8000-000000000001"}
	api.Customer.Name, api.Customer.Email, api.Customer.Mobile = "API buyer", "api@example.invalid", "+628123456789"
	apiOrder, err := svc.CreateOrder(ctx, biz, api)
	if err != nil || emails(apiOrder.InvoiceID) != 1 {
		t.Fatalf("API order email: %+v %v", apiOrder, err)
	}

	// At most three unpaid embed orders per email; a retry of an existing
	// order and other addresses are not affected.
	for _, id := range []string{"second", "third"} {
		if _, err = order(id, "Visitor@Example.invalid", planPublic, ""); err != nil {
			t.Fatalf("order %s: %v", id, err)
		}
	}
	if _, err = order("fourth", "visitor@example.invalid", planPublic, ""); !errors.Is(err, payment.ErrEmbedOrderRefused) {
		t.Fatalf("fourth unpaid order: %v", err)
	}
	if retry, err := order("first", "visitor@example.invalid", planPublic, "SAVE10"); err != nil || retry.InvoiceID != first.InvoiceID {
		t.Fatalf("retry of an existing order: %+v %v", retry, err)
	}
	if _, err = order("someone-else", "other@example.invalid", planPublic, ""); err != nil {
		t.Fatal(err)
	}
	var orphans int
	if err = db.Get(&orphans, `SELECT COUNT(*) FROM merchant_orders WHERE external_order_id LIKE 'embed\_%' AND subscription_id IS NULL`); err != nil || orphans != 0 {
		t.Fatalf("refused order left a row: %d %v", orphans, err)
	}

	// A used trial gets the same refusal as the order limit.
	if _, err = order("trial-1", "trial@example.invalid", trialPublic, ""); err != nil {
		t.Fatal(err)
	}
	_, err = order("trial-2", "trial@example.invalid", trialPublic, "")
	if !errors.Is(err, payment.ErrEmbedOrderRefused) || !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("repeated trial: %v", err)
	}

	// An expired checkout gives the coupon back and ends the order; an
	// order without a coupon keeps its pending invoice.
	var used int
	if err = db.Get(&used, `SELECT used_count FROM coupons WHERE code='SAVE10'`); err != nil || used != 1 {
		t.Fatalf("coupon reserved: %d %v", used, err)
	}
	other, err := order("no-coupon", "plain@example.invalid", planPublic, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE checkout_sessions SET expires_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute' WHERE invoice_id IN ($1,$2)`, first.InvoiceID, other.InvoiceID); err != nil {
		t.Fatal(err)
	}
	if _, err = checkout.RunMaintenance(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&used, `SELECT used_count FROM coupons WHERE code='SAVE10'`); err != nil || used != 0 {
		t.Fatalf("coupon not given back: %d %v", used, err)
	}
	var state struct {
		Invoice      string `db:"invoice"`
		Subscription string `db:"subscription"`
	}
	read := func(invoiceID string) {
		t.Helper()
		if err := db.Get(&state, `SELECT i.status AS invoice, s.status AS subscription FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id WHERE i.id=$1`, invoiceID); err != nil {
			t.Fatal(err)
		}
	}
	read(first.InvoiceID)
	if state.Invoice != "cancelled" || state.Subscription != "cancelled" {
		t.Fatalf("expired coupon order: %+v", state)
	}
	var emailStatus string
	if err = db.Get(&emailStatus, `SELECT status FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1`, first.InvoiceID); err != nil || emailStatus != "cancelled" {
		t.Fatalf("queued email of a cancelled order: %s %v", emailStatus, err)
	}
	read(other.InvoiceID)
	if state.Invoice != "pending" || state.Subscription != "pending" {
		t.Fatalf("order without coupon changed: %+v", state)
	}
	// Running maintenance again gives nothing back twice.
	if _, err = checkout.RunMaintenance(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&used, `SELECT used_count FROM coupons WHERE code='SAVE10'`); err != nil || used != 0 {
		t.Fatalf("coupon released twice: %d %v", used, err)
	}
}
