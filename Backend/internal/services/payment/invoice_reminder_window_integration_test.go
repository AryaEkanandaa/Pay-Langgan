package payment_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
	billingrepo "pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/emailrender/emailrendertest"
)

// invoice_due reminders are queued from 24 hours before the due date until 6
// hours after it; an overdue reminder uses the overdue text, and invoices
// whose window closed since the previous pass are counted as missed.
func TestInvoiceReminderWindowPostgres(t *testing.T) {
	db := paymentTestDB(t)
	ctx := context.Background()
	svc := billing.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db))
	const biz = "b4e3c702-c7fa-595f-a950-3a764254372b"
	if _, err := svc.SetReminderPreferences(ctx, biz, true, ""); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE businesses SET email_reminders_enabled_at=NOW()-INTERVAL '2 days' WHERE email_reminders_enabled_at IS NOT NULL`)
	cases := []struct {
		number string
		due    time.Duration // relative to at
		status string
	}{
		{"INV-SOON", 12 * time.Hour, "pending"},       // queued
		{"INV-EDGE", 24 * time.Hour, "pending"},       // queued (window end is inclusive)
		{"INV-LATE", -3 * time.Hour, "pending"},       // queued, overdue
		{"INV-TOO-EARLY", 30 * time.Hour, "pending"},  // not yet
		{"INV-MISSED", -7 * time.Hour, "pending"},     // window closed in (since, at]
		{"INV-OLD-MISS", -10 * time.Hour, "pending"},  // closed before since: not counted
		{"INV-PAID", -3 * time.Hour, "paid"},          // paid: nothing
		{"INV-GRACE-EDGE", -6 * time.Hour, "pending"}, // exactly 6h late: window closed now
	}
	for i, c := range cases {
		exec(`INSERT INTO invoices(id,subscription_id,invoice_number,amount,status,due_date,created_at)
 VALUES($1,'00000000-0000-4000-8000-000000000001',$2,150000,$3,($4::timestamptz AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day')`,
			fmt.Sprintf("00000000-0000-4000-9000-%012d", i+1), c.number, c.status, at.Add(c.due))
	}
	result, err := svc.QueueReminders(ctx, at, at.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// Missed: INV-MISSED (7h late) and INV-GRACE-EDGE (window closes at
	// exactly 6h); INV-OLD-MISS closed before the previous pass.
	if result.Invoices != 3 || result.Overdue != 1 || result.Missed != 2 || result.Trials != 0 {
		t.Fatalf("result = %+v", result)
	}
	var queued []string
	if err = db.Select(&queued, `SELECT i.invoice_number FROM email_deliveries e JOIN invoices i ON i.id=e.invoice_id WHERE e.event_type='invoice_due'`); err != nil {
		t.Fatal(err)
	}
	sort.Strings(queued)
	if strings.Join(queued, ",") != "INV-EDGE,INV-LATE,INV-SOON" {
		t.Fatalf("queued = %v", queued)
	}
	// A second pass queues nothing again and no longer counts INV-MISSED.
	again, err := svc.QueueReminders(ctx, at.Add(time.Minute), at)
	if err != nil || again.Invoices != 0 || again.Missed != 0 {
		t.Fatalf("second pass = %+v %v", again, err)
	}

	// Sending: the overdue reminder carries the overdue text, the others the
	// regular reminder text.
	cfg := config.Load()
	cfg.EmailDeliveryMode = "preview"
	renderer := emailrendertest.New(t)
	cfg.EmailRendererURL = renderer.URL
	cfg.EmailPreviewDir = t.TempDir()
	cfg.APIPublicURL = "https://backend.example.invalid"
	if _, err = svc.RunCheckoutEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	subjects := map[string]string{}
	for _, call := range renderer.Calls() {
		invoice, _ := call.Props["invoice"].(map[string]any)
		number, _ := invoice["number"].(string)
		subject, _ := call.Props["subjectOverride"].(string)
		subjects[number] = subject
	}
	if !strings.Contains(subjects["INV-LATE"], "sudah jatuh tempo") || !strings.HasPrefix(subjects["INV-SOON"], "Pengingat invoice") || len(subjects) != 3 {
		t.Fatalf("subjects = %#v", subjects)
	}
	var previewed int
	if err = db.Get(&previewed, `SELECT count(*) FROM email_deliveries WHERE event_type='invoice_due' AND status='previewed'`); err != nil || previewed != 3 {
		t.Fatalf("previewed = %d %v", previewed, err)
	}

	// A queued reminder whose invoice is now more than 6 hours late is not
	// sent any more (for example after a long worker outage).
	exec(`UPDATE invoices SET due_date=(NOW() AT TIME ZONE 'UTC')-INTERVAL '7 hours' WHERE invoice_number='INV-SOON'`)
	exec(`UPDATE email_deliveries SET status='queued',next_attempt_at=NOW(),rendered_html=NULL
 WHERE event_type<>'invoice_issued' AND invoice_id=(SELECT id FROM invoices WHERE invoice_number='INV-SOON')`)
	if _, err = svc.RunCheckoutEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = db.Get(&status, `SELECT e.status FROM email_deliveries e JOIN invoices i ON i.id=e.invoice_id WHERE e.event_type<>'invoice_issued' AND i.invoice_number='INV-SOON'`); err != nil || status != "cancelled" {
		t.Fatalf("stale reminder status = %q %v", status, err)
	}
}
