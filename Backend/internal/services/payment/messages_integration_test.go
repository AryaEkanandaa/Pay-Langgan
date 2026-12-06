package payment_test

import (
	"context"
	"errors"
	"testing"

	billingrepo "pay-langgan/internal/repositories/billing"
	billingservice "pay-langgan/internal/services/billing"
)

// Run with PAYMENT_INTEGRATION=1. Phase 4.3: an invoice autopay may not
// charge (above the consented amount) sends no "card payment failed" email;
// the business sees it in the activity log and the customer gets the usual
// invoice email, once.
func TestAutopayOutsideConsentSendsInvoiceEmail(t *testing.T) {
	db, s, p := autopayFixture(t)
	sqlExec(t, db, `UPDATE subscription_autopay SET max_amount=100000`)
	sqlExec(t, db, `UPDATE businesses SET meta='{"invoice":{"auto_send":true}}'`)
	for i := 0; i < 2; i++ {
		if _, err := s.RunMaintenance(context.Background(), 10); err != nil {
			t.Fatal(err)
		}
	}
	if p.chargeCalls != 0 {
		t.Fatal("charge sent above the consented amount")
	}
	assertDBString(t, db, `SELECT status||':'||failure_code FROM autopay_charges`, "failed:amount_outside_consent")
	assertDBString(t, db, `SELECT status FROM invoices`, "pending")
	assertDBString(t, db, `SELECT count(*)::text FROM email_deliveries WHERE event_type='payment_failed'`, "0")
	assertDBString(t, db, `SELECT count(*)::text FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id='00000000-0000-4000-8000-000000000001' AND status='queued'`, "1")
	assertDBString(t, db, `SELECT count(*)::text||' '||max(new_value->>'invoice_number')||' '||max(new_value->>'max_amount')||' '||bool_and(user_id IS NULL)::text
 FROM audit_logs WHERE action='autopay_outside_consent' AND entity_type='subscription'`, "1 INV-TEST 100000 true")
}

// Without automatic invoice emails the business decides: nothing is mailed,
// but the skipped charge is still in the activity log.
func TestAutopayOutsideConsentRespectsInvoiceEmailSetting(t *testing.T) {
	db, s, _ := autopayFixture(t)
	sqlExec(t, db, `UPDATE subscription_autopay SET max_amount=100000`)
	if _, err := s.RunMaintenance(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	assertDBString(t, db, `SELECT count(*)::text FROM email_deliveries WHERE event_type='payment_failed'`, "0")
	assertDBString(t, db, `SELECT count(*)::text FROM email_deliveries WHERE event_type='invoice_issued'`, "0")
	assertDBString(t, db, `SELECT count(*)::text FROM audit_logs WHERE action='autopay_outside_consent'`, "1")
}

// Marking an invoice paid by hand says why it is refused.
func TestMarkPaidRefusalMessages(t *testing.T) {
	db, s, p := autopayFixture(t)
	const invoice, biz = "00000000-0000-4000-8000-000000000001", "b4e3c702-c7fa-595f-a950-3a764254372b"
	invoices := billingservice.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db))

	// An autopay charge whose result is unknown.
	p.chargeErr = context.DeadlineExceeded
	if _, err := s.RunMaintenance(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	if _, err := invoices.MarkPaid(invoice, biz, ""); !errors.Is(err, billingservice.ErrPaymentUnderReview) {
		t.Fatalf("uncertain autopay: %v", err)
	}
	// A charge still with the gateway.
	sqlExec(t, db, `UPDATE autopay_charges SET status='pending'`)
	if _, err := invoices.MarkPaid(invoice, biz, ""); !errors.Is(err, billingservice.ErrPaymentInProgress) {
		t.Fatalf("pending autopay: %v", err)
	}
	// Settled invoices.
	sqlExec(t, db, `UPDATE autopay_charges SET status='failed'`)
	sqlExec(t, db, `UPDATE invoices SET status='cancelled'`)
	if _, err := invoices.MarkPaid(invoice, biz, ""); !errors.Is(err, billingservice.ErrInvoiceCancelled) {
		t.Fatalf("cancelled invoice: %v", err)
	}
	sqlExec(t, db, `UPDATE invoices SET status='pending'`)
	if _, err := invoices.MarkPaid(invoice, biz, ""); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	if _, err := invoices.MarkPaid(invoice, biz, ""); !errors.Is(err, billingservice.ErrInvoicePaid) {
		t.Fatalf("paid invoice: %v", err)
	}
}
