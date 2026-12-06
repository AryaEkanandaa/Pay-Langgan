package payment_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	catalogsvc "pay-langgan/internal/services/catalog"
	"pay-langgan/internal/services/emailrender/emailrendertest"
	"strings"
	"sync"
	"testing"
	"time"

	billingrepo "pay-langgan/internal/repositories/billing"
	paymentrepo "pay-langgan/internal/repositories/payment"
	billing "pay-langgan/internal/services/billing"
	payment "pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/publiclink"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

func TestMerchantCheckoutOptionsAndTrial(t *testing.T) {
	db := paymentTestDB(t)
	_, err := db.Exec(`
 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month');
 INSERT INTO add_ons(id,service_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Extra seats',25000,'monthly'),('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Yearly seats',25000,'yearly');
 INSERT INTO product_add_ons(product_id,add_on_id) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001'),('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000002');
 INSERT INTO businesses(id,name) VALUES('f568ae28-8932-5414-8570-ef3fa6f34c5a','Other tenant');
 INSERT INTO services(id,business_id,name) VALUES('00000000-0000-4000-8000-000000000002','f568ae28-8932-5414-8570-ef3fa6f34c5a','Other service');
 INSERT INTO products(id,service_id,name) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000002','Other product');
 INSERT INTO add_ons(id,service_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000002','Private addon',10000,'monthly');
 INSERT INTO product_add_ons(product_id,add_on_id) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000003');
 INSERT INTO coupons(id,business_id,code,discount_type,discount_value,max_usage) VALUES('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','SAVE10','percentage',10,10),('00000000-0000-4000-8000-000000000002','b4e3c702-c7fa-595f-a950-3a764254372b','ONCE','fixed',10000,1),('00000000-0000-4000-8000-000000000003','b4e3c702-c7fa-595f-a950-3a764254372b','FREE','percentage',100,10),('00000000-0000-4000-8000-000000000004','f568ae28-8932-5414-8570-ef3fa6f34c5a','PRIVATE','fixed',5000,5);
 INSERT INTO plans(id,product_id,name,price,billing_cycle,trial_days) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Trial Pro',100000,'monthly',7);`)
	if err != nil {
		t.Fatal(err)
	}
	baseGateway, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	gateway := &trialSessionProvider{SessionProvider: baseGateway}
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), gateway, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	svc := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	site, err := svc.CreateEmbedSite(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var publicPlan string
	db.Get(&publicPlan, `SELECT public_id FROM plans WHERE id='00000000-0000-4000-8000-000000000001'`)
	options := []payment.CheckoutAddOn{{AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 2}}
	// Catalog visibility persists and is enforced for both public quotes and orders.
	catalog := catalogsvc.NewAddOnService(catalogrepo.NewAddOnRepository(db), catalogrepo.NewProductRepository(db), catalogrepo.NewServiceRepository(db))
	hidden := false
	if _, err := db.Exec(``); err != nil {
		t.Fatal(err)
	}
	created, err := catalog.Create("b4e3c702-c7fa-595f-a950-3a764254372b", models.CreateAddOnRequest{ProductID: "00000000-0000-4000-8000-000000000001", Name: "Admin only", Price: 10000, BillingCycle: "monthly", VisibleInCheckout: &hidden}, "")
	if err != nil || created.VisibleInCheckout {
		t.Fatalf("create hidden addon: %+v %v", created, err)
	}
	if _, err := catalog.Update(created.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", models.UpdateAddOnRequest{Name: "Admin only updated"}, ""); err != nil {
		t.Fatal(err)
	}
	stored, err := catalog.GetByID(created.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || stored.VisibleInCheckout {
		t.Fatalf("omitted visibility must preserve hidden state: %+v %v", stored, err)
	}
	addon, err := catalog.Update("00000000-0000-4000-8000-000000000001", "b4e3c702-c7fa-595f-a950-3a764254372b", models.UpdateAddOnRequest{VisibleInCheckout: &hidden}, "")
	if err != nil || addon.VisibleInCheckout {
		t.Fatalf("hide addon: %+v %v", addon, err)
	}
	listed, err := svc.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "")
	if err != nil || len(listed.AddOns) != 0 {
		t.Fatalf("hidden addon listed: %+v %v", listed, err)
	}
	if _, err := svc.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, options, ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("hidden addon accepted by quote: %v", err)
	}
	hiddenRequest := payment.MerchantOrderRequest{ExternalOrderID: "hidden-addon", PlanID: "00000000-0000-4000-8000-000000000001", AddOns: options}
	hiddenRequest.Customer.Name = "Buyer"
	hiddenRequest.Customer.Email = "hidden@example.invalid"
	hiddenRequest.Customer.Mobile = "+628123456789"
	if _, err := svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", hiddenRequest); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("hidden addon accepted by order: %v", err)
	}
	visible := true
	if _, err := catalog.Update("00000000-0000-4000-8000-000000000001", "b4e3c702-c7fa-595f-a950-3a764254372b", models.UpdateAddOnRequest{VisibleInCheckout: &visible}, ""); err != nil {
		t.Fatal(err)
	}
	quote, err := svc.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, options, "SAVE10")
	if err != nil || quote.Amount != 180000 || quote.DueNow != 180000 || len(quote.Items) != 3 || len(quote.AddOns) != 1 {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
	makeRequest := func(ref, email string) payment.MerchantOrderRequest {
		r := payment.MerchantOrderRequest{ExternalOrderID: ref, PlanID: "00000000-0000-4000-8000-000000000001", AddOns: options, CouponCode: "SAVE10"}
		r.Customer.Name = "Buyer"
		r.Customer.Email = email
		r.Customer.Mobile = "+628123456789"
		return r
	}
	req := makeRequest("options-order", "options@example.invalid")
	order, err := svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req)
	if err != nil {
		t.Fatal(err)
	}
	if order.SubscriptionStatus != "pending" {
		t.Fatalf("unpaid order active: %+v", order)
	}
	var amount float64
	db.Get(&amount, `SELECT amount FROM invoices WHERE id=$1`, order.InvoiceID)
	if amount != quote.Amount {
		t.Fatalf("invoice=%v quote=%v", amount, quote.Amount)
	}
	retry, err := svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req)
	if err != nil || retry.InvoiceID != order.InvoiceID {
		t.Fatalf("retry %+v %v", retry, err)
	}
	req.AddOns = []payment.CheckoutAddOn{{AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 3}}
	if _, err = svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("changed request must conflict: %v", err)
	}
	for _, bad := range [][]payment.CheckoutAddOn{{{AddOnID: "00000000-0000-4000-8000-000000000002", Quantity: 1}}, {{AddOnID: "00000000-0000-4000-8000-000000000003", Quantity: 1}}, {{AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 0}}, {{AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 1}, {AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 1}}} {
		if _, err = svc.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, bad, ""); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("invalid addons accepted: %+v %v", bad, err)
		}
	}
	for _, code := range []string{"PRIVATE", "MISSING"} {
		if _, err = svc.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, code); !errors.Is(err, payment.ErrCouponUnavailable) {
			t.Fatalf("invalid coupon %s: %v", code, err)
		}
	}
	// Concurrent orders must not spend the last coupon slot twice.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, ref := range []string{"quota-a", "quota-b"} {
		wg.Add(1)
		go func(ref string, i int) {
			defer wg.Done()
			r := makeRequest(ref, ref+"@example.invalid")
			r.CouponCode = "ONCE"
			_, e := svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", r)
			results <- e
		}(ref, i)
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		} else if !errors.Is(e, utils.ErrBadRequest) {
			t.Fatal(e)
		}
	}
	if success != 1 {
		t.Fatalf("coupon quota successes=%d", success)
	}
	free := makeRequest("free-order", "free@example.invalid")
	free.CouponCode = "FREE"
	freeOrder, err := svc.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", free)
	if err != nil || freeOrder.InvoiceStatus != "paid" || freeOrder.CheckoutURL != "" || freeOrder.SubscriptionStatus != "active" {
		t.Fatalf("free=%+v %v", freeOrder, err)
	}
	var trialPublic string
	db.Get(&trialPublic, `SELECT public_id FROM plans WHERE id='00000000-0000-4000-8000-000000000002'`)
	trialQuote, err := svc.QuoteEmbedPlan(ctx, site.PublicID, trialPublic, options, "SAVE10")
	if err != nil || trialQuote.TrialDays != 7 || trialQuote.DueNow != 0 || trialQuote.Amount != 135000 {
		t.Fatalf("trial quote=%+v %v", trialQuote, err)
	}
	trial := payment.EmbedOrderRequest{PlanPublicID: trialPublic, RequestID: "trial-request", AddOns: options, CouponCode: "SAVE10"}
	trial.Customer.Name = "Trial buyer"
	trial.Customer.Email = "trial@example.invalid"
	trial.Customer.Mobile = "+628123456789"
	first, err := svc.CreateEmbedOrder(ctx, site.PublicID, "", trial)
	if err != nil || first.InvoiceID != "" || first.CheckoutURL == "" || first.SubscriptionStatus != "pending" || first.TrialEndsAt != nil {
		t.Fatalf("trial=%+v %v", first, err)
	}
	again, err := svc.CreateEmbedOrder(ctx, site.PublicID, "", trial)
	if err != nil || again.SubscriptionID != first.SubscriptionID {
		t.Fatalf("trial retry=%+v %v", again, err)
	}
	trial.RequestID = "another-trial"
	if _, err = svc.CreateEmbedOrder(ctx, site.PublicID, "", trial); !errors.Is(err, payment.ErrEmbedOrderRefused) {
		t.Fatalf("repeat trial=%v", err)
	}
	var count int
	db.Get(&count, `SELECT count(*) FROM invoices WHERE subscription_id=$1`, first.SubscriptionID)
	if count != 0 {
		t.Fatal("trial billed early")
	}
	// Isolate renewal to this subscription; no provider calls or SMTP sends.
	completed := finishTestTrial(t, checkout, first, gateway)
	first.TrialEndsAt = completed.TrialEndsAt
	db.Exec(`UPDATE subscriptions SET next_billing_date=NULL WHERE id<>$1`, first.SubscriptionID)
	result, err := billing.NewRenewalService(db).Run(ctx, first.TrialEndsAt.Add(time.Second), 10)
	if err != nil || result.InvoicesCreated != 1 || len(result.Failures) > 0 {
		t.Fatalf("renewal=%+v %v", result, err)
	}
	renewed, err := svc.GetOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", first.ExternalOrderID)
	if err != nil || renewed.InvoiceID == "" || renewed.InvoiceStatus != "pending" || renewed.SubscriptionStatus != "pending" {
		t.Fatalf("renewed=%+v %v", renewed, err)
	}
	db.Get(&amount, `SELECT amount FROM invoices WHERE id=$1`, renewed.InvoiceID)
	if amount != 135000 {
		t.Fatalf("trial first bill=%v", amount)
	}
	var used int
	db.Get(&used, `SELECT used_count FROM coupons WHERE code='SAVE10'`)
	if used != 2 {
		t.Fatalf("coupon consumed again on retry: %d", used)
	}
	if err := db.Get(&count, `SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued'`); err != nil || count != 2 {
		t.Fatalf("trial+free confirmation count=%d %v", count, err)
	}
	// Trial retries and paid replays do not enqueue duplicates; rollback leaves no job.
	rollbackTx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rollbackTx.Exec(`UPDATE invoices SET status='paid' WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil {
		t.Fatal(err)
	}
	if err = billing.QueuePaymentConfirmation(ctx, rollbackTx, "00000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	if err = rollbackTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&count, `SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND invoice_id='00000000-0000-4000-8000-000000000001'`); err != nil || count != 0 {
		t.Fatal("confirmation survived payment rollback")
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = billing.QueuePaymentConfirmation(ctx, tx, freeOrder.InvoiceID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	invoiceService := billing.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db))
	previewDir := t.TempDir()
	emailCfg := &config.Config{EmailDeliveryMode: "preview", EmailPreviewDir: previewDir, EmailRendererURL: emailrendertest.New(t).URL, JWTSecret: "test-only-public-link-secret"}
	if _, err = invoiceService.RunCheckoutEmailBatch(ctx, emailCfg); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&count, `SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND status='previewed' AND attempts=1`); err != nil || count != 2 {
		t.Fatalf("confirmation worker count=%d %v", count, err)
	}
	var jobs []struct {
		ID    string `db:"id"`
		Event string `db:"event_type"`
		Nonce []byte `db:"token_nonce"`
	}
	if err = db.Select(&jobs, `SELECT id,event_type,token_nonce FROM email_deliveries WHERE event_type<>'invoice_issued'`); err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		body, err := os.ReadFile(filepath.Join(previewDir, fmt.Sprintf("checkout-%s.html", job.ID)))
		if err != nil {
			t.Fatal(err)
		}
		if job.Event == "trial_started" {
			if !strings.Contains(string(body), "trial-started") || !strings.Contains(string(body), "Extra seats") {
				t.Fatal("trial preview missing snapshot")
			}
		} else {
			token, err := publiclink.Token(emailCfg.JWTSecret, publiclink.CheckoutEmail, job.Nonce)
			if err != nil {
				t.Fatal(err)
			}
			id, biz, _, err := invoiceService.PublicEmailInvoice(ctx, token)
			if err != nil || id != freeOrder.InvoiceID || biz != "b4e3c702-c7fa-595f-a950-3a764254372b" {
				t.Fatalf("receipt link %s %s %v", id, biz, err)
			}
		}
	}
	if _, err = invoiceService.RunCheckoutEmailBatch(ctx, emailCfg); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&count, `SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND attempts=1`); err != nil || count != 2 {
		t.Fatal("worker replay duplicated confirmations")
	}
}
