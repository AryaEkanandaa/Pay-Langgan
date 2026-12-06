package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/models"
	billingrepo "pay-langgan/internal/repositories/billing"
	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentservice "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

func TestCancelMerchantCheckoutReleasesPendingOrder(t *testing.T) {
	db := paymentTestDB(t)
	_, err := db.Exec(`
	 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month')`)
	if err != nil {
		t.Fatal(err)
	}
	mock, _ := provider.NewXenditProvider("", "callback-secret", "https://api.xendit.co", true)
	checkout, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), mock, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := paymentservice.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	req := paymentservice.MerchantOrderRequest{ExternalOrderID: "first", PlanID: "00000000-0000-4000-8000-000000000001"}
	req.Customer.Name, req.Customer.Email, req.Customer.Mobile = "Buyer", "buyer@example.invalid", "+628123456789"
	order, err := merchant.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(order.CheckoutURL, "http://localhost:5173/checkout/")
	// The invoice email is still waiting in the queue when the order is cancelled.
	if _, err = db.Exec(`INSERT INTO email_deliveries(event_type,invoice_id,subscription_id,business_id,business_name,customer_name,recipient,settings,public_token)
 SELECT 'invoice_issued',id,subscription_id,'b4e3c702-c7fa-595f-a950-3a764254372b','Studio Test','Buyer','buyer@example.invalid','{}','queued-invoice-email-token-for-cancel-test' FROM invoices WHERE id=$1
 ON CONFLICT(event_type,invoice_id) DO UPDATE SET status='queued',last_error=NULL`, order.InvoiceID); err != nil {
		t.Fatal(err)
	}
	started, err := checkout.Start(ctx, token, models.StartCheckoutRequest{Name: req.Customer.Name, Email: req.Customer.Email, Mobile: req.Customer.Mobile})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := checkout.Cancel(ctx, token)
	if err != nil || cancelled.CheckoutStatus != "cancelled" {
		t.Fatalf("cancelled=%+v err=%v", cancelled, err)
	}
	var reference string
	if err = db.Get(&reference, `SELECT reference_id FROM checkout_sessions WHERE invoice_id=$1`, order.InvoiceID); err != nil {
		t.Fatal(err)
	}
	providerSession, err := mock.GetCardSession(ctx, started.PaymentSessionID, reference)
	if err != nil || providerSession.Status != "CANCELED" {
		t.Fatalf("gateway session=%+v err=%v", providerSession, err)
	}
	if _, err = checkout.Start(ctx, token, models.StartCheckoutRequest{}); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("cancelled checkout started: %v", err)
	}
	var invoiceStatus, subscriptionStatus string
	if err = db.QueryRow(`SELECT i.status,s.status FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id WHERE i.id=$1`, order.InvoiceID).Scan(&invoiceStatus, &subscriptionStatus); err != nil {
		t.Fatal(err)
	}
	if invoiceStatus != "cancelled" || subscriptionStatus != "cancelled" {
		t.Fatalf("invoice=%s subscription=%s", invoiceStatus, subscriptionStatus)
	}
	var email struct {
		Status    string  `db:"status"`
		LastError *string `db:"last_error"`
	}
	if err = db.Get(&email, `SELECT status,last_error FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1`, order.InvoiceID); err != nil {
		t.Fatal(err)
	}
	if email.Status != "cancelled" || email.LastError == nil || *email.LastError != "invoice_not_pending" {
		t.Fatalf("queued invoice email after cancelling the order: %+v", email)
	}
	req.ExternalOrderID = "second"
	if _, err = merchant.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req); err != nil {
		t.Fatalf("new checkout after cancellation: %v", err)
	}
}

func TestCancelTrialCardSessionBeforeVerification(t *testing.T) {
	db := paymentTestDB(t)
	_, err := db.Exec(`
	 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month');
	 INSERT INTO plans(id,product_id,name,price,billing_cycle,trial_days) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Trial',100000,'monthly',7);
	 INSERT INTO coupons(id,business_id,code,discount_type,discount_value,max_usage) VALUES('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','ONE','fixed',10000,1)`)
	if err != nil {
		t.Fatal(err)
	}
	mock, _ := provider.NewXenditProvider("", "callback-secret", "https://api.xendit.co", true)
	checkout, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), mock, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := paymentservice.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	req := paymentservice.MerchantOrderRequest{ExternalOrderID: "trial-first", PlanID: "00000000-0000-4000-8000-000000000002", CouponCode: "ONE"}
	req.Customer.Name, req.Customer.Email, req.Customer.Mobile = "Buyer", "buyer@example.invalid", "+628123456789"
	order, err := merchant.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(order.CheckoutURL, "http://localhost:5173/checkout/")
	started, err := checkout.Start(ctx, token, models.StartCheckoutRequest{CardConsent: true})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := checkout.Cancel(ctx, token)
	if err != nil || cancelled.CheckoutStatus != "cancelled" {
		t.Fatalf("cancelled=%+v err=%v", cancelled, err)
	}
	var reference string
	if err = db.Get(&reference, `SELECT reference_id FROM trial_card_sessions WHERE subscription_id=$1`, order.SubscriptionID); err != nil {
		t.Fatal(err)
	}
	providerSession, err := mock.GetCardSession(ctx, started.PaymentSessionID, reference)
	if err != nil || providerSession.Status != "CANCELED" {
		t.Fatalf("gateway session=%+v err=%v", providerSession, err)
	}
	var subscriptionStatus string
	if err = db.Get(&subscriptionStatus, `SELECT status FROM subscriptions WHERE id=$1`, order.SubscriptionID); err != nil || subscriptionStatus != "cancelled" {
		t.Fatalf("subscription=%s err=%v", subscriptionStatus, err)
	}
	var used int
	if err = db.Get(&used, `SELECT used_count FROM coupons WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil || used != 0 {
		t.Fatalf("coupon usage=%d err=%v", used, err)
	}
	req.ExternalOrderID = "trial-second"
	if _, err = merchant.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req); err != nil {
		t.Fatalf("new trial after cancel: %v", err)
	}
}

func TestCancelMidtransCheckoutBeforeCardCharge(t *testing.T) {
	db := paymentTestDB(t)
	_, err := db.Exec(`
	 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month')`)
	if err != nil {
		t.Fatal(err)
	}
	mock, _ := provider.NewXenditProvider("", "callback-secret", "https://api.xendit.co", true)
	checkout, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), mock, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	checkout.SetBusinessGatewayResolver(midtransTestResolver{&paymentservice.BusinessGatewayRuntime{BusinessID: "b4e3c702-c7fa-595f-a950-3a764254372b", Config: paymentservice.BusinessGatewayInput{Provider: "midtrans", Environment: "sandbox", MidtransClientKey: "client", MidtransServerKey: "server"}}})
	merchant := paymentservice.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	req := paymentservice.MerchantOrderRequest{ExternalOrderID: "midtrans-cancel", PlanID: "00000000-0000-4000-8000-000000000001"}
	req.Customer.Name, req.Customer.Email, req.Customer.Mobile = "Buyer", "buyer@example.invalid", "+628123456789"
	order, err := merchant.CreateOrder(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", req)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(order.CheckoutURL, "http://localhost:5173/checkout/")
	started, err := checkout.Start(ctx, token, models.StartCheckoutRequest{Name: req.Customer.Name, Email: req.Customer.Email, Mobile: req.Customer.Mobile})
	if err != nil || started.Mode != "CORE" {
		t.Fatalf("start=%+v err=%v", started, err)
	}
	cancelled, err := checkout.Cancel(ctx, token)
	if err != nil || cancelled.CheckoutStatus != "cancelled" {
		t.Fatalf("cancelled=%+v err=%v", cancelled, err)
	}
	if _, err = checkout.Start(ctx, token, models.StartCheckoutRequest{}); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("cancelled Midtrans checkout started: %v", err)
	}
}
