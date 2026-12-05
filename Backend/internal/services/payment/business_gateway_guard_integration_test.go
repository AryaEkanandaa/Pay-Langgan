package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentsvc "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. The gateway cannot be changed or removed
// while a checkout, trial card registration or autopay charge is open at it,
// and new credentials are checked with one read-only provider call.
func TestBusinessGatewayGuardPostgres(t *testing.T) {
	const (
		business = "b4e3c702-c7fa-595f-a950-3a764254372b"
		invoice  = "00000000-0000-4000-8000-000000000001"
		sub      = "00000000-0000-4000-8000-000000000001"
		customer = "00000000-0000-4000-8000-000000000001"
	)
	db := paymentTestDB(t)
	ctx := context.Background()
	gateways := paymentsvc.NewBusinessGatewayService(db, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", "https://api.example.invalid")
	check := paymentsvc.CredentialsVerified
	gateways.SetCredentialVerifier(func(context.Context, paymentsvc.BusinessGatewayInput) paymentsvc.CredentialCheck { return check })
	xendit := paymentsvc.BusinessGatewayInput{Provider: "xendit", Environment: "sandbox", XenditSecretKey: "xnd_development_one", XenditCallbackToken: "callback-one"}
	midtrans := paymentsvc.BusinessGatewayInput{Provider: "midtrans", Environment: "sandbox", MidtransMerchantID: "M123456", MidtransClientKey: "client", MidtransServerKey: "server"}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	currentProvider := func() string {
		t.Helper()
		var p string
		if err := db.Get(&p, `SELECT provider FROM business_payment_gateways WHERE business_id=$1`, business); err != nil {
			t.Fatal(err)
		}
		return p
	}

	saved, err := gateways.Save(ctx, business, xendit, "")
	if err != nil || saved.Status != "verified" || saved.VerifiedAt == nil {
		t.Fatalf("verified save: %+v %v", saved, err)
	}
	check = paymentsvc.CredentialsRejected
	if _, err = gateways.Save(ctx, business, midtrans, ""); !errors.Is(err, utils.ErrBadRequest) || !strings.Contains(err.Error(), "Midtrans menolak") {
		t.Fatalf("rejected key saved: %v", err)
	}
	if currentProvider() != "xendit" {
		t.Fatal("rejected key replaced the gateway")
	}
	check = paymentsvc.CredentialsUnchecked
	if saved, err = gateways.Save(ctx, business, xendit, ""); err != nil || saved.Status != "configured" || saved.VerifiedAt != nil {
		t.Fatalf("unchecked save: %+v %v", saved, err)
	}

	busy := func(want string) {
		t.Helper()
		_, err := gateways.Save(ctx, business, midtrans, "")
		var gatewayBusy *paymentsvc.ErrGatewayBusy
		if !errors.Is(err, utils.ErrConflict) || !errors.As(err, &gatewayBusy) || !strings.Contains(err.Error(), "diganti") || !strings.Contains(err.Error(), want) {
			t.Fatalf("save with %q open: %v", want, err)
		}
		if err := gateways.Delete(ctx, business, ""); !errors.Is(err, utils.ErrConflict) || !strings.Contains(err.Error(), "dihapus") || !strings.Contains(err.Error(), want) {
			t.Fatalf("delete with %q open: %v", want, err)
		}
		if currentProvider() != "xendit" {
			t.Fatal("gateway changed while a payment was open")
		}
	}

	// An open customer checkout.
	mockXendit, err := provider.NewXenditProvider("", "unused", "https://api.xendit.co", true)
	if err != nil {
		t.Fatal(err)
	}
	checkouts, err := paymentsvc.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), mockXendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkouts.SetPublicLinkSecret("test-only-public-link-secret")
	if _, err = checkouts.CreateLink(ctx, invoice, business); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE checkout_sessions SET status='active',provider_session_id='ps-open' WHERE invoice_id=$1`, invoice)
	busy("1 checkout pelanggan")
	exec(`UPDATE checkout_sessions SET status='expired' WHERE invoice_id=$1`, invoice)

	// A trial card registration being created.
	exec(`INSERT INTO trial_card_sessions(subscription_id,business_id,public_token,public_token_hash,reference_id,provider,account_fingerprint,status,
 trial_days,amount,items,expires_at) VALUES ($1,$2,'trial_token',repeat('a',64),'trial_card_ref','xendit','fp','creating',7,150000,'[]',NOW()+INTERVAL '1 hour')`, sub, business)
	busy("1 pendaftaran kartu")
	exec(`UPDATE trial_card_sessions SET status='completed' WHERE subscription_id=$1`, sub)

	// An autopay charge waiting for review.
	exec(`INSERT INTO payment_methods(id,customer_id,provider,token) VALUES ('00000000-0000-4000-8000-0000000000a1',$1,'xendit','pt-test')`, customer)
	exec(`INSERT INTO payments(id,invoice_id,provider,amount,status) VALUES ('00000000-0000-4000-8000-0000000000a2',$1,'xendit',150000,'pending')`, invoice)
	exec(`INSERT INTO autopay_charges(invoice_id,payment_id,payment_method_id,reference_id,status) VALUES
 ($1,'00000000-0000-4000-8000-0000000000a2','00000000-0000-4000-8000-0000000000a1','autopay_ref','review_required')`, invoice)
	busy("1 debit otomatis")
	exec(`UPDATE autopay_charges SET status='failed' WHERE invoice_id=$1`, invoice)

	// Nothing open: the gateway can be changed and removed again.
	check = paymentsvc.CredentialsVerified
	if saved, err = gateways.Save(ctx, business, midtrans, ""); err != nil || saved.Provider != "midtrans" || saved.Status != "verified" {
		t.Fatalf("save after payments closed: %+v %v", saved, err)
	}
	if err = gateways.Delete(ctx, business, ""); err != nil {
		t.Fatal(err)
	}
	if err = gateways.Delete(ctx, business, ""); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}
