package platformbilling

import (
	"context"
	"os"
	"testing"
	"time"

	"pay-langgan/internal/config"
	provider "pay-langgan/pkg/payment"
)

// The trial ends, the grace period runs out, the business becomes inactive
// and pays again: each step leaves the subscription, invoices and email queue
// as the plan describes.
func TestTrialGraceInactiveLifecyclePostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	const business = "7b2e3f90-4c65-4da0-9e83-2f4b5c6d7e8f"
	const admin = "00000000-0000-4000-8000-0000000000b1"
	const staff = "00000000-0000-4000-8000-0000000000b2"
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('` + business + `','Siklus');
INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ('` + admin + `','` + business + `','Pemilik','pemilik@example.com','unused','admin'),
 ('` + staff + `','` + business + `','Sales','sales@example.com','unused','sales');
INSERT INTO platform_subscriptions(business_id,status,trial_ends_at) VALUES
 ('` + business + `','trialing',(NOW() AT TIME ZONE 'UTC') + INTERVAL '2 days')`); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(db, &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	emails := func(kind string) int {
		t.Helper()
		var n int
		if err := db.Get(&n, `SELECT count(*) FROM platform_email_deliveries WHERE business_id=$1 AND kind=$2`, business, kind); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// H-3 reminder goes to the admin only, once.
	for i := 0; i < 2; i++ {
		if _, err := svc.RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	if n := emails("trial_ending"); n != 1 {
		t.Fatalf("trial ending emails = %d, want 1 (admin only, once)", n)
	}

	// The worker records the trial start once.
	for i := 0; i < 2; i++ {
		if _, err := svc.RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	var started int
	if err := db.Get(&started, `SELECT COUNT(*) FROM audit_logs WHERE business_id=$1 AND action='platform_trial_started'`, business); err != nil || started != 1 {
		t.Fatalf("trial started entries = %d %v, want 1", started, err)
	}

	// The trial ends: first invoice at the plan price, grace period starts.
	if _, err := db.Exec(`UPDATE platform_subscriptions SET trial_ends_at=(NOW() AT TIME ZONE 'UTC') - INTERVAL '1 minute' WHERE business_id=$1`, business); err != nil {
		t.Fatal(err)
	}
	result, err := svc.RunOnce(ctx, 10)
	if err != nil || result.TrialsEnded != 1 {
		t.Fatalf("trial end: %+v %v", result, err)
	}
	status, err := svc.Status(ctx, business)
	if err != nil || status.Status != "past_due" || status.PendingInvoice == nil || status.PendingInvoice.Amount != MonthlyPrice ||
		status.GraceEndsAt == nil || status.GraceEndsAt.Sub(*status.TrialEndsAt) != GraceDays*24*time.Hour {
		t.Fatalf("after trial: %+v %v", status, err)
	}
	if n := emails("invoice_due"); n != 1 {
		t.Fatalf("invoice due emails = %d, want 1", n)
	}

	// Day 5 of 8: "3 hari lagi" reminder.
	if _, err := db.Exec(`UPDATE platform_subscriptions SET grace_ends_at=(NOW() AT TIME ZONE 'UTC') + INTERVAL '68 hours' WHERE business_id=$1`, business); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if emails("inactive_soon") != 1 || emails("inactive_tomorrow") != 0 {
		t.Fatal("want only the inactive soon email on day 5")
	}

	// One day before the grace period ends: "besok" reminder.
	if _, err := db.Exec(`UPDATE platform_subscriptions SET grace_ends_at=(NOW() AT TIME ZONE 'UTC') + INTERVAL '20 hours' WHERE business_id=$1`, business); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if emails("inactive_tomorrow") != 1 {
		t.Fatal("missing inactive tomorrow email")
	}

	// Grace over: inactive, unpaid invoice voided, admins told.
	if _, err := db.Exec(`UPDATE platform_subscriptions SET grace_ends_at=(NOW() AT TIME ZONE 'UTC') - INTERVAL '1 minute' WHERE business_id=$1`, business); err != nil {
		t.Fatal(err)
	}
	result, err = svc.RunOnce(ctx, 10)
	if err != nil || result.Deactivated != 1 {
		t.Fatalf("deactivate: %+v %v", result, err)
	}
	status, err = svc.Status(ctx, business)
	if err != nil || status.Status != "inactive" || status.InactiveAt == nil || status.PendingInvoice != nil {
		t.Fatalf("after grace: %+v %v", status, err)
	}
	var voided int
	if err := db.Get(&voided, `SELECT count(*) FROM platform_invoices WHERE business_id=$1 AND status='void' AND voided_at IS NOT NULL`, business); err != nil || voided != 1 {
		t.Fatalf("voided invoices = %d %v", voided, err)
	}
	if emails("inactive") != 1 {
		t.Fatal("missing inactive email")
	}
	var logged int
	if err := db.Get(&logged, `SELECT count(*) FROM audit_logs WHERE business_id=$1
 AND action IN ('platform_trial_ended','platform_account_inactive','void_platform_invoice')`, business); err != nil || logged != 3 {
		t.Fatalf("audit entries = %d %v", logged, err)
	}

	// Paying again: a fresh invoice from today, then active and reactivated.
	checkout, err := svc.Start(ctx, business, admin, true)
	if err != nil {
		t.Fatal(err)
	}
	svc.EnableSimulation()
	if err := svc.SimulatePayment(ctx, business); err != nil {
		t.Fatal(err)
	}
	var sub struct {
		Status      string     `db:"status"`
		Reactivated *time.Time `db:"reactivated_at"`
		Inactive    *time.Time `db:"inactive_at"`
		Consented   *int64     `db:"consented_amount"`
		Start       time.Time  `db:"period_start"`
	}
	if err := db.Get(&sub, `SELECT s.status,s.reactivated_at,s.inactive_at,s.consented_amount,i.period_start
 FROM platform_subscriptions s JOIN platform_invoices i ON i.business_id=s.business_id WHERE i.id=$1`, checkout.InvoiceID); err != nil {
		t.Fatal(err)
	}
	if sub.Status != "active" || sub.Reactivated == nil || sub.Inactive != nil || sub.Consented == nil || *sub.Consented != MonthlyPrice ||
		time.Since(sub.Start) > time.Minute {
		t.Fatalf("after paying: %+v", sub)
	}
}

// A scheduled price applies to periods starting on or after its date, and
// auto-debit stops above the consented amount until the admin agrees again.
func TestScheduledPriceAndReconsentPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	const business = "8c3f4a01-5d76-4eb1-8f94-3a5b6c7d8e90"
	const admin = "00000000-0000-4000-8000-0000000000c1"
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('` + business + `','Harga');
INSERT INTO users(id,business_id,name,email,password,role) VALUES ('` + admin + `','` + business + `','Pemilik','harga@example.com','unused','admin');
INSERT INTO platform_subscriptions(business_id,status,billing_anchor,paid_through,next_billing_date,payment_token_id,
 auto_renew_consent_at,auto_renew_consent_expires_at,consented_amount) VALUES ('` + business + `','active',
 (NOW() AT TIME ZONE 'UTC')-INTERVAL '2 months',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute',(NOW() AT TIME ZONE 'UTC'),
 'pt-harga',(NOW() AT TIME ZONE 'UTC')-INTERVAL '3 months',(NOW() AT TIME ZONE 'UTC')+INTERVAL '9 months',300000);
UPDATE platform_plans SET pending_price=350000,pending_price_effective_at=NOW()-INTERVAL '1 hour' WHERE is_default`); err != nil {
		t.Fatal(err)
	}
	fake := &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}
	svc, err := NewService(db, fake, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	result, err := svc.RunOnce(ctx, 10)
	if err != nil || result.InvoicesCreated != 1 || result.PricesApplied != 1 || result.AutopayStarted != 0 || fake.charges != 0 {
		t.Fatalf("renewal above consent: %+v %v charges=%d", result, err, fake.charges)
	}
	status, err := svc.Status(ctx, business)
	if err != nil || status.PendingInvoice == nil || status.PendingInvoice.Amount != 350000 || !status.NeedsReconsent ||
		status.Plan.Amount != 350000 || status.Plan.ConsentText != ConsentText(350000) {
		t.Fatalf("status above consent: %+v %v", status, err)
	}
	var due int
	if err := db.Get(&due, `SELECT count(*) FROM platform_email_deliveries WHERE business_id=$1 AND kind='invoice_due'`, business); err != nil || due != 1 {
		t.Fatalf("manual payment email = %d %v", due, err)
	}
	status, err = svc.Reconsent(ctx, business, admin, true)
	if err != nil || status.NeedsReconsent || status.ConsentedAmount == nil || *status.ConsentedAmount != 350000 {
		t.Fatalf("reconsent: %+v %v", status, err)
	}
	var logged int
	if err := db.Get(&logged, `SELECT count(*) FROM audit_logs WHERE business_id=$1 AND action='reconsent_platform_auto_renew'
 AND new_value->>'consent_text'=$2`, business, ConsentText(350000)); err != nil || logged != 1 {
		t.Fatalf("reconsent audit = %d %v", logged, err)
	}
	// The invoice predates the new consent, so it is still paid manually.
	if result, err = svc.RunOnce(ctx, 10); err != nil || result.AutopayStarted != 0 {
		t.Fatalf("debit of invoice from before consent: %+v %v", result, err)
	}
}

func TestCancelledPriceChangeEmailIsNotSentPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	const business = "9d4e5b12-6e87-4fc2-9a05-4b6c7d8e9f01"
	var planID string
	if err := db.Get(&planID, `UPDATE platform_plans SET pending_price=350000,pending_price_effective_at=NOW()+INTERVAL '30 days'
 WHERE is_default RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var effective time.Time
	if err := db.Get(&effective, `SELECT pending_price_effective_at FROM platform_plans WHERE id=$1`, planID); err != nil {
		t.Fatal(err)
	}
	key := "price_change:" + planID + ":" + effective.UTC().Format(time.RFC3339)
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ($1,'Batal harga')`, business); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_email_deliveries(business_id,kind,dedupe_key,recipient,props)
 VALUES ($1,'price_change',$2,'pemilik@example.com','{"subject":"Harga berubah"}')`, business, key+":user-1"); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{EmailDeliveryMode: "preview"}
	m := NewMailer(db, cfg)
	ctx := context.Background()
	if current, err := m.priceChangeCurrent(ctx, key+":user-1"); err != nil || !current {
		t.Fatalf("scheduled change: current=%v %v", current, err)
	}
	// Saving the current price again clears the schedule: the email is dropped unsent.
	if _, err := db.Exec(`UPDATE platform_plans SET pending_price=NULL,pending_price_effective_at=NULL WHERE id=$1`, planID); err != nil {
		t.Fatal(err)
	}
	if err := m.RunEmailBatch(ctx); err != nil {
		t.Fatal(err)
	}
	var status, lastError string
	if err := db.QueryRow(`SELECT status,COALESCE(last_error,'') FROM platform_email_deliveries WHERE business_id=$1`, business).Scan(&status, &lastError); err != nil ||
		status != "cancelled" || lastError != "price_change_cancelled" {
		t.Fatalf("email after cancel: %s %s %v", status, lastError, err)
	}
}
