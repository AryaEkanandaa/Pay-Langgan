package platformbilling

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Run with PLATFORM_BILLING_INTEGRATION=1. A checkout payment for an invoice
// that is already paid is answered with success, kept for review as a double
// payment and recorded once in the platform activity log.
func TestDuplicateCheckoutPaymentPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	const (
		biz = "50000000-0000-4000-8000-000000000001"
		inv = "60000000-0000-4000-8000-000000000001"
	)
	db := platformTestDB(t)
	execAll(t, db,
		`INSERT INTO businesses(id,name) VALUES ('`+biz+`','Dobel')`,
		`INSERT INTO platform_subscriptions(business_id) VALUES ('`+biz+`')`,
		`INSERT INTO platform_invoices(id,business_id,period_start,period_end,amount,due_date) VALUES
 ('`+inv+`','`+biz+`',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',300000,(NOW() AT TIME ZONE 'UTC'))`,
		`INSERT INTO platform_checkout_sessions(invoice_id,reference_id,provider_session_id,status) VALUES ('`+inv+`','platform_dup','ps-dup','active')`,
	)
	// The invoice is paid another way (for example by a Super Admin) while the
	// checkout is still open at Xendit.
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	var period struct {
		Start time.Time `db:"period_start"`
		End   time.Time `db:"period_end"`
	}
	if err = tx.Get(&period, `SELECT period_start,period_end FROM platform_invoices WHERE id=$1`, inv); err != nil {
		t.Fatal(err)
	}
	if err = MarkInvoicePaid(context.Background(), tx, biz, inv, period.Start, period.End); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(db, newStuckProvider(), "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	completed, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "data": map[string]any{
		"payment_session_id": "ps-dup", "reference_id": "platform_dup", "status": "COMPLETED", "currency": "IDR",
		"amount": MonthlyPrice, "payment_id": "py-dup"}})
	expired, _ := json.Marshal(map[string]any{"event": "payment_session.expired", "data": map[string]any{
		"payment_session_id": "ps-dup", "reference_id": "platform_dup", "status": "EXPIRED", "currency": "IDR", "amount": MonthlyPrice}})
	for i, event := range [][]byte{completed, completed, expired} {
		if err = svc.Webhook(ctx, "test-token", event); err != nil {
			t.Fatalf("webhook %d: %v", i, err)
		}
	}
	var session struct {
		Status    string  `db:"status"`
		LastError *string `db:"last_error"`
	}
	if err = db.Get(&session, `SELECT status,last_error FROM platform_checkout_sessions WHERE reference_id='platform_dup'`); err != nil {
		t.Fatal(err)
	}
	if session.Status != "review_required" || session.LastError == nil || *session.LastError != "duplicate_payment" {
		t.Fatalf("double payment not kept for review: %+v", session)
	}
	var logged struct {
		Count     int    `db:"count"`
		PaymentID string `db:"payment_id"`
	}
	if err = db.Get(&logged, `SELECT COUNT(*) AS count, MAX(new_value->>'payment_id') AS payment_id FROM platform_audit_logs
 WHERE action='platform_duplicate_payment' AND business_id=$1 AND actor_id IS NULL`, biz); err != nil {
		t.Fatal(err)
	}
	if logged.Count != 1 || logged.PaymentID != "py-dup" {
		t.Fatalf("platform activity: %+v", logged)
	}
	var paidCount int
	if err = db.Get(&paidCount, `SELECT COUNT(*) FROM platform_invoices WHERE business_id=$1 AND status='paid'`, biz); err != nil || paidCount != 1 {
		t.Fatalf("invoice changed: %d %v", paidCount, err)
	}
}
