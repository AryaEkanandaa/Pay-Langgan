package platformadmin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	provider "pay-langgan/pkg/payment"
)

// fakeSessions is Xendit for one checkout session.
type fakeSessions struct {
	status     string
	cancelErr  error
	cancelled  int
	reference  string
	sessionID  string
	getCalls   int
	cancelCall int
}

func (f *fakeSessions) GetCardSession(_ context.Context, id, reference string) (*provider.XenditSessionResponse, error) {
	f.getCalls++
	if id != f.sessionID || reference != f.reference {
		return nil, fmt.Errorf("session not found")
	}
	return &provider.XenditSessionResponse{PaymentSessionID: id, ReferenceID: reference, Status: f.status}, nil
}

func (f *fakeSessions) CancelHostedSession(_ context.Context, id, reference string) (*provider.XenditSessionResponse, error) {
	f.cancelCall++
	if f.cancelErr != nil {
		return nil, f.cancelErr
	}
	if id != f.sessionID || reference != f.reference || f.status != "ACTIVE" {
		return nil, fmt.Errorf("not active")
	}
	f.status = "CANCELED"
	f.cancelled++
	return &provider.XenditSessionResponse{PaymentSessionID: id, ReferenceID: reference, Status: "CANCELED"}, nil
}

// Run with PLATFORM_BILLING_INTEGRATION=1. Before a Super Admin marks an
// invoice paid, its open checkout is cancelled at Xendit; a checkout that is
// already paid, cannot be cancelled or is just being opened stops it. A double
// payment kept for review shows up in the console.
func TestMarkPaidClosesCheckoutPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	ctx := context.Background()
	const session = "00000000-0000-4000-8000-0000000000e1"
	fake := &fakeSessions{status: "COMPLETED", reference: "platform_close_test", sessionID: "ps-close"}
	svc := NewService(db, fake)
	set := func(q string) {
		t.Helper()
		if _, err := owner.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	invoiceStatus := func() string {
		t.Helper()
		var status string
		if err := owner.Get(&status, `SELECT status FROM platform_invoices WHERE id=$1`, invOne); err != nil {
			t.Fatal(err)
		}
		return status
	}
	set(`INSERT INTO platform_checkout_sessions(id,invoice_id,reference_id,provider_session_id,status)
 VALUES ('` + session + `','` + invOne + `','platform_close_test','ps-close','active')`)

	if _, err := svc.MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrCheckoutPaid) {
		t.Fatalf("paid checkout: %v", err)
	}
	fake.status, fake.cancelErr = "ACTIVE", fmt.Errorf("xendit unavailable")
	if _, err := svc.MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrCheckoutCancel) {
		t.Fatalf("cancel failure: %v", err)
	}
	set(`UPDATE platform_checkout_sessions SET status='creating', provider_session_id=NULL, created_at=(NOW() AT TIME ZONE 'UTC') WHERE id='` + session + `'`)
	calls := fake.getCalls
	if _, err := NewService(db, nil).MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrCheckoutStarting) {
		t.Fatalf("checkout being opened: %v", err)
	}
	if invoiceStatus() != "pending" || fake.getCalls != calls {
		t.Fatalf("refused payment changed something: %s", invoiceStatus())
	}

	set(`UPDATE platform_checkout_sessions SET status='active', provider_session_id='ps-close' WHERE id='` + session + `'`)
	fake.cancelErr = nil
	inv, err := svc.MarkInvoicePaid(ctx, invOne, "Transfer BCA", superOne)
	if err != nil || inv.Status != "paid" || fake.cancelled != 1 {
		t.Fatalf("mark paid with an open checkout: %+v %v cancelled=%d", inv, err, fake.cancelled)
	}
	var row struct {
		Status    string `db:"status"`
		Cancelled string `db:"cancelled"`
	}
	if err = owner.Get(&row, `SELECT cs.status, l.new_value->>'checkouts_cancelled' AS cancelled
 FROM platform_checkout_sessions cs, platform_audit_logs l
 WHERE cs.id=$1 AND l.action='mark_platform_invoice_paid' AND l.entity_id=$2`, session, invOne); err != nil {
		t.Fatal(err)
	}
	if row.Status != "expired" || row.Cancelled != "1" {
		t.Fatalf("after mark paid: %+v", row)
	}

	// A payment that still arrives for it is kept as a double payment
	// (platformbilling.applySessionEvent); the console lists it for review.
	set(`UPDATE platform_checkout_sessions SET status='review_required', last_error='duplicate_payment' WHERE id='` + session + `'`)
	charges, _, err := svc.Repo().Charges(ctx, "checkout", "review_required", 1, 20)
	if err != nil || len(charges) != 1 || charges[0].ID != session || charges[0].FailureCode == nil || *charges[0].FailureCode != "duplicate_payment" {
		t.Fatalf("review list: %+v %v", charges, err)
	}
	overview, err := svc.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range overview.Attention {
		found = found || (item.Kind == "checkout_failed" && item.EntityID == session)
	}
	if !found {
		t.Fatalf("double payment missing from the attention list: %+v", overview.Attention)
	}
	health, err := svc.Repo().Health(ctx)
	if err != nil || health.StuckCheckouts != 1 {
		t.Fatalf("health: %+v %v", health, err)
	}
}
