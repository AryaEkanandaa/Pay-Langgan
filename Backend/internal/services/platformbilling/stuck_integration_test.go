package platformbilling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"pay-langgan/internal/database"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// stuckProvider scripts the recurring charge answers and counts session polls.
type stuckProvider struct {
	*fakeProvider
	create      func(provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error)
	poll        func(string) (*provider.RecurringChargeResponse, error)
	hostedCalls int
}

func (p *stuckProvider) CreateRecurringCharge(_ context.Context, r provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error) {
	p.charges++
	if p.create == nil {
		return nil, fmt.Errorf("unexpected charge")
	}
	return p.create(r)
}

func (p *stuckProvider) GetRecurringCharge(_ context.Context, id string) (*provider.RecurringChargeResponse, error) {
	if p.poll == nil {
		return nil, fmt.Errorf("unexpected poll")
	}
	return p.poll(id)
}

func (p *stuckProvider) GetHostedSession(ctx context.Context, id string) (*provider.XenditSessionResponse, error) {
	p.hostedCalls++
	return p.fakeProvider.GetHostedSession(ctx, id)
}

func newStuckProvider() *stuckProvider {
	return &stuckProvider{fakeProvider: &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}}
}

func execAll(t *testing.T, db *database.DB, statements ...string) {
	t.Helper()
	for _, q := range statements {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
}

type chargeState struct {
	Status    string  `db:"status"`
	Code      *string `db:"failure_code"`
	RequestID *string `db:"provider_request_id"`
	Invoice   string  `db:"invoice_status"`
}

func readCharge(t *testing.T, db *database.DB, invoiceID string) chargeState {
	t.Helper()
	var c chargeState
	if err := db.Get(&c, `SELECT ac.status,ac.failure_code,ac.provider_request_id,i.status AS invoice_status
 FROM platform_autopay_charges ac JOIN platform_invoices i ON i.id=ac.invoice_id WHERE ac.invoice_id=$1`, invoiceID); err != nil {
		t.Fatal(err)
	}
	return c
}

func code(c chargeState) string {
	if c.Code == nil {
		return ""
	}
	return *c.Code
}

// Run with PLATFORM_BILLING_INTEGRATION=1. An autopay charge never stays in
// "creating": a success answer that cannot settle the invoice goes to review,
// a charge with a request ID is polled, and one without is swept to review.
func TestStuckAutopayChargesPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	const (
		bizRenew  = "10000000-0000-4000-8000-000000000001"
		bizPolled = "10000000-0000-4000-8000-000000000002"
		bizOld    = "10000000-0000-4000-8000-000000000003"
		bizNew    = "10000000-0000-4000-8000-000000000004"
		invRenew  = "20000000-0000-4000-8000-000000000001"
		invPolled = "20000000-0000-4000-8000-000000000002"
		invOld    = "20000000-0000-4000-8000-000000000003"
		invNew    = "20000000-0000-4000-8000-000000000004"
	)
	db := platformTestDB(t)
	execAll(t, db,
		`INSERT INTO businesses(id,name) VALUES ('`+bizRenew+`','Renew'),('`+bizPolled+`','Polled'),('`+bizOld+`','Old'),('`+bizNew+`','New')`,
		// bizRenew is due for an automatic debit.
		`INSERT INTO platform_subscriptions(business_id,status,billing_anchor,paid_through,next_billing_date,payment_token_id,
 auto_renew_consent_at,auto_renew_consent_expires_at,consented_amount) VALUES ('`+bizRenew+`','past_due',
 (NOW() AT TIME ZONE 'UTC')-INTERVAL '1 month',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',
 'pt-renew',(NOW() AT TIME ZONE 'UTC')-INTERVAL '2 months',(NOW() AT TIME ZONE 'UTC')+INTERVAL '10 months',300000)`,
		`INSERT INTO platform_invoices(id,business_id,period_start,period_end,amount,due_date) VALUES
 ('`+invRenew+`','`+bizRenew+`',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',(NOW() AT TIME ZONE 'UTC')+INTERVAL '29 days',300000,(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day'),
 ('`+invPolled+`','`+bizPolled+`',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',(NOW() AT TIME ZONE 'UTC')+INTERVAL '29 days',300000,(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day'),
 ('`+invOld+`','`+bizOld+`',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',(NOW() AT TIME ZONE 'UTC')+INTERVAL '29 days',300000,(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day'),
 ('`+invNew+`','`+bizNew+`',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',(NOW() AT TIME ZONE 'UTC')+INTERVAL '29 days',300000,(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day')`,
		// The worker stopped after Xendit accepted this charge.
		`INSERT INTO platform_autopay_charges(invoice_id,reference_id,provider_request_id,status,created_at,next_check_at) VALUES
 ('`+invPolled+`','platform_autopay_polled','pr-polled','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second')`,
		// No answer from Xendit at all: old enough to sweep, and too recent.
		`INSERT INTO platform_autopay_charges(invoice_id,reference_id,status,created_at) VALUES
 ('`+invOld+`','platform_autopay_old','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '6 minutes'),
 ('`+invNew+`','platform_autopay_new','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute')`,
	)
	fake := newStuckProvider()
	var renewReference string
	fake.create = func(r provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error) {
		renewReference = r.ReferenceID
		// SUCCEEDED without a payment ID: the invoice cannot be settled from it.
		return &provider.RecurringChargeResponse{PaymentRequestID: "pr-renew", ReferenceID: r.ReferenceID, Currency: "IDR",
			Amount: r.Amount, Status: "SUCCEEDED"}, nil
	}
	fake.poll = func(id string) (*provider.RecurringChargeResponse, error) {
		switch id {
		case "pr-polled":
			return &provider.RecurringChargeResponse{PaymentRequestID: id, ReferenceID: "platform_autopay_polled", Currency: "IDR",
				Amount: MonthlyPrice, Status: "SUCCEEDED", PaymentID: "py-polled"}, nil
		case "pr-renew":
			return &provider.RecurringChargeResponse{PaymentRequestID: id, ReferenceID: renewReference, Currency: "IDR",
				Amount: MonthlyPrice, Status: "SUCCEEDED", PaymentID: "py-renew"}, nil
		}
		return nil, fmt.Errorf("unknown request %s", id)
	}
	svc, err := NewService(db, fake, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	result, err := svc.RunOnce(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if result.AutopayStarted != 1 || fake.charges != 1 || result.StuckCharges != 1 || result.AutopayChecked != 1 {
		t.Fatalf("first batch: %+v charges=%d", result, fake.charges)
	}
	if c := readCharge(t, db, invRenew); c.Status != "review_required" || code(c) != "settlement_requires_review" ||
		c.RequestID == nil || *c.RequestID != "pr-renew" || c.Invoice != "pending" {
		t.Fatalf("success without payment ID: %+v %s", c, code(c))
	}
	if c := readCharge(t, db, invPolled); c.Status != "succeeded" || c.Invoice != "paid" {
		t.Fatalf("creating charge with a request ID was not polled: %+v", c)
	}
	if c := readCharge(t, db, invOld); c.Status != "review_required" || code(c) != "charge_outcome_uncertain" || c.Invoice != "pending" {
		t.Fatalf("stuck charge not swept: %+v %s", c, code(c))
	}
	if c := readCharge(t, db, invNew); c.Status != "creating" {
		t.Fatalf("recent charge swept: %+v", c)
	}

	// The charge in review waits before it is asked again, then settles once
	// Xendit reports the payment.
	again, err := svc.RunOnce(ctx, 10)
	if err != nil || again.AutopayChecked != 0 || again.AutopayStarted != 0 || fake.charges != 1 {
		t.Fatalf("second batch: %+v %v charges=%d", again, err, fake.charges)
	}
	execAll(t, db, `UPDATE platform_autopay_charges SET next_check_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second' WHERE invoice_id='`+invRenew+`'`)
	if _, err = svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if c := readCharge(t, db, invRenew); c.Status != "succeeded" || c.Invoice != "paid" {
		t.Fatalf("review charge did not settle: %+v", c)
	}
	var paidThrough bool
	if err = db.Get(&paidThrough, `SELECT s.status='active' AND s.paid_through=i.period_end FROM platform_subscriptions s
 JOIN platform_invoices i ON i.business_id=s.business_id WHERE i.id=$1`, invRenew); err != nil || !paidThrough {
		t.Fatalf("subscription after settlement: %v %v", paidThrough, err)
	}
}

// Run with PLATFORM_BILLING_INTEGRATION=1. A checkout session stuck in
// "creating" is closed so a new checkout can start, a late payment for it is
// still applied, and active sessions are polled on their own schedule.
func TestStuckCheckoutSessionsPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	const (
		bizRetry  = "30000000-0000-4000-8000-000000000001"
		bizLate   = "30000000-0000-4000-8000-000000000002"
		bizRecent = "30000000-0000-4000-8000-000000000003"
		admin     = "30000000-0000-4000-8000-0000000000a1"
		invRetry  = "40000000-0000-4000-8000-000000000001"
		invLate   = "40000000-0000-4000-8000-000000000002"
		invRecent = "40000000-0000-4000-8000-000000000003"
	)
	db := platformTestDB(t)
	execAll(t, db,
		`INSERT INTO businesses(id,name) VALUES ('`+bizRetry+`','Retry'),('`+bizLate+`','Late'),('`+bizRecent+`','Recent')`,
		`INSERT INTO users(id,business_id,name,email,password,role) VALUES ('`+admin+`','`+bizRetry+`','Owner','owner@example.invalid','unused','admin')`,
		`INSERT INTO platform_subscriptions(business_id) VALUES ('`+bizRetry+`'),('`+bizLate+`'),('`+bizRecent+`')`,
		`INSERT INTO platform_invoices(id,business_id,period_start,period_end,amount,due_date) VALUES
 ('`+invRetry+`','`+bizRetry+`',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',300000,(NOW() AT TIME ZONE 'UTC')),
 ('`+invLate+`','`+bizLate+`',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',300000,(NOW() AT TIME ZONE 'UTC')),
 ('`+invRecent+`','`+bizRecent+`',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',300000,(NOW() AT TIME ZONE 'UTC'))`,
		`INSERT INTO platform_checkout_sessions(invoice_id,reference_id,status,created_at) VALUES
 ('`+invRetry+`','platform_retry','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '3 minutes'),
 ('`+invLate+`','platform_late','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '3 minutes'),
 ('`+invRecent+`','platform_recent','creating',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute')`,
	)
	fake := newStuckProvider()
	svc, err := NewService(db, fake, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = svc.Start(ctx, bizRetry, admin, true); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("checkout started next to a creating session: %v", err)
	}

	result, err := svc.RunOnce(ctx, 10)
	if err != nil || result.StuckSessions != 2 {
		t.Fatalf("sweep: %+v %v", result, err)
	}
	sessionState := func(reference string) (status string, lastError *string) {
		t.Helper()
		var row struct {
			Status    string  `db:"status"`
			LastError *string `db:"last_error"`
		}
		if err := db.Get(&row, `SELECT status,last_error FROM platform_checkout_sessions WHERE reference_id=$1`, reference); err != nil {
			t.Fatal(err)
		}
		return row.Status, row.LastError
	}
	for _, ref := range []string{"platform_retry", "platform_late"} {
		if status, last := sessionState(ref); status != "failed" || last == nil || *last != "creation_uncertain" {
			t.Fatalf("%s not swept: %s %v", ref, status, last)
		}
	}
	if status, _ := sessionState("platform_recent"); status != "creating" {
		t.Fatalf("recent session swept: %s", status)
	}

	// The business can start again after the sweep.
	checkout, err := svc.Start(ctx, bizRetry, admin, true)
	if err != nil || checkout.InvoiceID != invRetry {
		t.Fatalf("new checkout after sweep: %+v %v", checkout, err)
	}

	// A payment that completes on the swept session still settles the invoice.
	event, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "data": map[string]any{
		"payment_session_id": "ps-late", "reference_id": "platform_late", "status": "COMPLETED", "currency": "IDR",
		"amount": MonthlyPrice, "payment_id": "py-late"}})
	if err = svc.Webhook(ctx, "test-token", event); err != nil {
		t.Fatal("late webhook:", err)
	}
	var invoiceStatus string
	if err = db.Get(&invoiceStatus, `SELECT status FROM platform_invoices WHERE id=$1`, invLate); err != nil || invoiceStatus != "paid" {
		t.Fatalf("late payment lost: %s %v", invoiceStatus, err)
	}
	if status, _ := sessionState("platform_late"); status != "completed" {
		t.Fatalf("late session: %s", status)
	}

	// Active sessions are polled when due, and then not again until their
	// next check.
	fake.hostedCalls = 0
	first, err := svc.RunOnce(ctx, 10)
	if err != nil || first.SessionsChecked != 1 || fake.hostedCalls != 1 {
		t.Fatalf("due session not polled: %+v %v calls=%d", first, err, fake.hostedCalls)
	}
	var later bool
	if err = db.Get(&later, `SELECT next_check_at >= (NOW() AT TIME ZONE 'UTC')+INTERVAL '50 seconds'
 FROM platform_checkout_sessions WHERE invoice_id=$1 AND status='active'`, invRetry); err != nil || !later {
		t.Fatalf("next check not moved: %v %v", later, err)
	}
	second, err := svc.RunOnce(ctx, 10)
	if err != nil || second.SessionsChecked != 0 || fake.hostedCalls != 1 {
		t.Fatalf("session polled before it was due: %+v %v calls=%d", second, err, fake.hostedCalls)
	}
	// Once due again, a completed session is settled by polling.
	session := fake.sessions[checkout.PaymentSessionID]
	session.Status, session.PaymentID = "COMPLETED", "py-retry"
	execAll(t, db, `UPDATE platform_checkout_sessions SET next_check_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second' WHERE invoice_id='`+invRetry+`' AND status='active'`)
	if third, err := svc.RunOnce(ctx, 10); err != nil || third.SessionsChecked != 1 {
		t.Fatalf("due again: %+v %v", third, err)
	}
	if err = db.Get(&invoiceStatus, `SELECT status FROM platform_invoices WHERE id=$1`, invRetry); err != nil || invoiceStatus != "paid" {
		t.Fatalf("polled payment not applied: %s %v", invoiceStatus, err)
	}
}
