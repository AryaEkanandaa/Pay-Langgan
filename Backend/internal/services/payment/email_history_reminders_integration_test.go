package payment_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"pay-langgan/internal/config"
	billingrepo "pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/emailrender/emailrendertest"
	"pay-langgan/internal/services/publiclink"
	"pay-langgan/internal/utils"
)

// Preview mode and an isolated schema: never sends email to a real recipient.
func TestEmailHistoryRemindersPostgres(t *testing.T) {
	db := paymentTestDB(t)
	ctx := context.Background()
	svc := billing.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db))
	exec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.Get(&n, query); err != nil {
			t.Fatal(err)
		}
		return n
	}
	p, err := svc.ReminderPreferences(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || p.Enabled {
		t.Fatalf("default opt-out: %+v %v", p, err)
	}
	if err = svc.QueueDueReminders(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued'`) != 0 {
		t.Fatal("queued without opt-in")
	}
	if _, err = svc.SetReminderPreferences(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", true, ""); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE businesses SET email_reminders_enabled_at=NOW()-INTERVAL '1 hour' WHERE email_reminders_enabled_at IS NOT NULL;
 UPDATE invoices SET due_date=(NOW() AT TIME ZONE 'UTC')+INTERVAL '12 hours',created_at=(NOW() AT TIME ZONE 'UTC') WHERE id='00000000-0000-4000-8000-000000000001';
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,billing_cycle,billing_anchor,trial_ends_at,created_at) VALUES
 ('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','trial',(NOW() AT TIME ZONE 'UTC'),'monthly',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days',(NOW() AT TIME ZONE 'UTC')),
 ('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','trial',(NOW() AT TIME ZONE 'UTC'),'monthly',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days',(NOW() AT TIME ZONE 'UTC')-INTERVAL '2 hours'),
 ('00000000-0000-4000-8000-000000000004','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','trial',(NOW() AT TIME ZONE 'UTC'),'monthly',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '5 days',(NOW() AT TIME ZONE 'UTC')),
 ('00000000-0000-4000-8000-000000000005','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','cancelled',(NOW() AT TIME ZONE 'UTC'),'monthly',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days',(NOW() AT TIME ZONE 'UTC'));
 INSERT INTO invoices(id,subscription_id,invoice_number,amount,status,due_date,created_at) VALUES
 ('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','INV-OLD',100,'pending',(NOW() AT TIME ZONE 'UTC')+INTERVAL '12 hours',(NOW() AT TIME ZONE 'UTC')-INTERVAL '2 hours'),
 ('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000001','INV-PAID',100,'paid',(NOW() AT TIME ZONE 'UTC')+INTERVAL '12 hours',(NOW() AT TIME ZONE 'UTC')),
 ('00000000-0000-4000-8000-000000000004','00000000-0000-4000-8000-000000000001','INV-FUTURE',100,'pending',(NOW() AT TIME ZONE 'UTC')+INTERVAL '3 days',(NOW() AT TIME ZONE 'UTC'));
 INSERT INTO businesses(id,name) VALUES('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other');`)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := svc.QueueDueReminders(ctx, time.Now()); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued'`) != 2 {
		t.Fatal("duplicates or ineligible reminders queued")
	}
	items, total, err := svc.CustomerEmailHistory(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "", "", "", 1)
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("history: %d %+v %v", total, items, err)
	}
	_, total, err = svc.CustomerEmailHistory(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "", "", "", 1)
	if err != nil || total != 0 {
		t.Fatal("history leaked to another tenant", err)
	}
	_, total, err = svc.CustomerEmailHistory(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "queued", "trial_ending", "Alya", 1)
	if err != nil || total != 1 {
		t.Fatal("filters", total, err)
	}
	if _, _, err = svc.CustomerEmailHistory(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "invalid", "", "", 1); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatal("invalid filter accepted", err)
	}
	var trialID, invoiceID string
	if err = db.Get(&trialID, `SELECT id FROM email_deliveries WHERE event_type='trial_ending'`); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&invoiceID, `SELECT id FROM email_deliveries WHERE event_type='invoice_due'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err = svc.CustomerEmailPreview(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "checkout", trialID); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("invented unprocessed preview", err)
	}
	cfg := config.Load()
	cfg.EmailDeliveryMode = "preview"
	renderer := emailrendertest.New(t)
	cfg.EmailRendererURL = renderer.URL
	cfg.EmailPreviewDir = t.TempDir()
	cfg.APIPublicURL = "https://backend.example.invalid"
	if _, err = svc.RunCheckoutEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND status='previewed' AND sent_at IS NULL AND rendered_html IS NOT NULL`) != 2 {
		t.Fatal("preview claimed delivery or missing rendered HTML")
	}
	subject, html, err := svc.CustomerEmailPreview(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "checkout", trialID)
	if err != nil || !strings.Contains(subject, "trial-ending") || !strings.Contains(html, "trial-ending") {
		t.Fatal("trial preview", subject, err)
	}
	if _, _, err = svc.CustomerEmailPreview(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "checkout", trialID); !errors.Is(err, utils.ErrNotFound) {
		t.Fatal("preview leaked", err)
	}
	var nonce []byte
	if err = db.Get(&nonce, `SELECT token_nonce FROM email_deliveries WHERE event_type<>'invoice_issued' AND id=$1`, invoiceID); err != nil {
		t.Fatal(err)
	}
	token, err := publiclink.Token(cfg.JWTSecret, publiclink.CheckoutEmail, nonce)
	if err != nil {
		t.Fatal(err)
	}
	id, business, _, err := svc.PublicEmailInvoice(ctx, token)
	if err != nil || id != "00000000-0000-4000-8000-000000000001" || business != "b4e3c702-c7fa-595f-a950-3a764254372b" {
		t.Fatal("reminder invoice link", id, business, err)
	}
	// Only failed emails can be retried; a simultaneous second retry must lose.
	if err = svc.RetryCustomerEmail(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "checkout", trialID, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("retried successful preview", err)
	}
	exec(`UPDATE email_deliveries SET status='failed' WHERE event_type<>'invoice_issued' AND id=$1`, trialID)
	if err = svc.RetryCustomerEmail(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "checkout", trialID, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("tenant retry allowed", err)
	}
	if err = svc.RetryCustomerEmail(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "checkout", trialID, ""); err != nil {
		t.Fatal(err)
	}
	if err = svc.RetryCustomerEmail(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "checkout", trialID, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("duplicate retry allowed", err)
	}
	if _, err = svc.SetReminderPreferences(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.RunCheckoutEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND status='cancelled'`) != 1 {
		t.Fatal("opt-out not honored")
	}
	// Re-check payment and trial state immediately before dispatch.
	exec(`UPDATE businesses SET email_reminders_enabled=TRUE,email_reminders_enabled_at=NOW()-INTERVAL '1 hour' WHERE email_reminders_enabled_at IS NOT NULL;
 UPDATE email_deliveries SET status='queued',next_attempt_at=NOW(),attempts=0 WHERE event_type<>'invoice_issued';
 UPDATE invoices SET status='paid' WHERE id='00000000-0000-4000-8000-000000000001';
 UPDATE subscriptions SET status='cancelled' WHERE id='00000000-0000-4000-8000-000000000002';`)
	if _, err = svc.RunCheckoutEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND status='cancelled'`) != 2 {
		t.Fatal("obsolete reminder dispatched")
	}
	// Invoice-issued mail shares the history, but stays a separate event.
	// The invoice is paid now, so it cannot be mailed until it is pending.
	if _, err = svc.QueueEmail(ctx, "00000000-0000-4000-8000-000000000001", "b4e3c702-c7fa-595f-a950-3a764254372b", ""); !errors.Is(err, billing.ErrInvoiceNotPending) {
		t.Fatal("paid invoice queued", err)
	}
	exec(`UPDATE invoices SET status='pending' WHERE id='00000000-0000-4000-8000-000000000001'`)
	if _, err = svc.QueueEmail(ctx, "00000000-0000-4000-8000-000000000001", "b4e3c702-c7fa-595f-a950-3a764254372b", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.RunEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	_, total, err = svc.CustomerEmailHistory(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "previewed", "invoice_issued", "", 1)
	if err != nil || total != 1 {
		t.Fatal("invoice queue missing from history", total, err)
	}
	exec(`INSERT INTO customers(id,business_id,name,email) VALUES('00000000-0000-4000-8000-000000000002','b4e3c702-c7fa-595f-a950-3a764254372b','Invalid','bad-address');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,trial_ends_at) VALUES('00000000-0000-4000-8000-000000000006','00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','trial',NOW(),(NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days');`)
	if err = svc.QueueDueReminders(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND subscription_id='00000000-0000-4000-8000-000000000006' AND status='failed' AND last_error='invalid_recipient'`) != 1 {
		t.Fatal("invalid recipient starves subsequent reminder batches")
	}
	// One-click unsubscribe from a reminder stops reminders for that customer
	// only, cancels the queued ones and is audited once.
	exec(`UPDATE email_deliveries SET status='queued',last_error=NULL,next_attempt_at=NOW() WHERE event_type<>'invoice_issued' AND id=$1`, invoiceID)
	if _, ok := billing.UnsubscribeToken(cfg.JWTSecret, trialID); !ok {
		t.Fatal("unsubscribe token for a delivery")
	}
	target, err := svc.UnsubscribeReminders(ctx, trialID)
	if err != nil || !target.OptedOut || target.BusinessID != "b4e3c702-c7fa-595f-a950-3a764254372b" || target.CustomerID != "00000000-0000-4000-8000-000000000001" {
		t.Fatal("unsubscribe", target, err)
	}
	if _, err = svc.UnsubscribeReminders(ctx, trialID); err != nil {
		t.Fatal("repeated unsubscribe", err)
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND status='cancelled' AND last_error='customer_unsubscribed'`) != 1 {
		t.Fatal("queued reminder of an unsubscribed customer not cancelled")
	}
	if count(`SELECT count(*) FROM audit_logs WHERE action='customer_unsubscribed_reminders' AND user_id IS NULL`) != 1 {
		t.Fatal("unsubscribe audit missing or repeated")
	}
	exec(`DELETE FROM email_deliveries WHERE event_type IN ('trial_ending','invoice_due')`)
	if err = svc.QueueDueReminders(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT count(*) FROM email_deliveries e JOIN subscriptions s ON s.id=e.subscription_id WHERE e.event_type<>'invoice_issued' AND s.customer_id='00000000-0000-4000-8000-000000000001'`) != 0 {
		t.Fatal("reminder queued for an unsubscribed customer")
	}
	if count(`SELECT count(*) FROM email_deliveries WHERE event_type<>'invoice_issued' AND subscription_id='00000000-0000-4000-8000-000000000006'`) != 1 {
		t.Fatal("other customers lost their reminders")
	}
	if _, err = svc.UnsubscribeReminders(ctx, "00000000-0000-4000-8000-0000000000ff"); !errors.Is(err, utils.ErrNotFound) {
		t.Fatal("unknown delivery", err)
	}
	if count(`SELECT count(*) FROM audit_logs WHERE action='update_email_reminders'`) != 2 {
		t.Fatal("reminder toggles not audited")
	}
}
