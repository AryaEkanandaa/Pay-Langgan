package platformbilling

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PLATFORM_BILLING_INTEGRATION=1. Turning auto-renewal back on needs
// fresh consent, only works while the paid period runs and a card is saved,
// and is recorded in the audit log.
func TestResumeRenewalPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	const (
		biz      = "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2"
		otherBiz = "c0b96150-8769-5628-ac16-7eb8a0923c3c"
		admin    = "00000000-0000-4000-8000-000000000001"
		sales    = "00000000-0000-4000-8000-000000000002"
		outsider = "00000000-0000-4000-8000-000000000003"
	)
	db := platformTestDB(t)
	mustExec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO businesses(id,name) VALUES ('` + biz + `','One'),('` + otherBiz + `','Two')`)
	mustExec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ('` + admin + `','` + biz + `','Owner','owner@example.invalid','unused','admin'),
 ('` + sales + `','` + biz + `','Ayu','ayu@example.invalid','unused','sales'),
 ('` + outsider + `','` + otherBiz + `','Luar','luar@example.invalid','unused','admin')`)
	// A paid subscription with a saved card, 10 days left in the period.
	mustExec(`INSERT INTO platform_subscriptions(business_id,status,billing_anchor,paid_through,next_billing_date,payment_token_id,
 auto_renew_consent_at,auto_renew_consent_expires_at,consent_reference) VALUES ('` + biz + `','active',
 (NOW() AT TIME ZONE 'UTC')-INTERVAL '20 days',(NOW() AT TIME ZONE 'UTC')+INTERVAL '10 days',(NOW() AT TIME ZONE 'UTC')+INTERVAL '10 days',
 'pt-test',(NOW() AT TIME ZONE 'UTC')-INTERVAL '20 days',(NOW() AT TIME ZONE 'UTC')+INTERVAL '345 days','checkbox:v1:user:first')`)

	fake := &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}
	svc, err := NewService(db, fake, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	auditCount := func() int {
		t.Helper()
		var n int
		if err := db.Get(&n, `SELECT count(*) FROM audit_logs WHERE business_id=$1 AND action='resume_platform_auto_renew'`, biz); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, err = svc.ResumeRenewal(ctx, biz, admin, true); !errors.Is(err, ErrRenewalNotCancelled) || !RenewalConflict(err) {
		t.Fatalf("resume while auto-renewal is on: %v", err)
	}
	if err = svc.Cancel(ctx, biz, ""); err != nil {
		t.Fatal(err)
	}
	status, err := svc.Status(ctx, biz)
	if err != nil || status.Status != "cancelled" || status.AutoRenew || !status.CanResumeRenewal {
		t.Fatalf("cancelled status: %+v %v", status, err)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, admin, false); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("resume without consent: %v", err)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, sales, true); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("resume by sales: %v", err)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, outsider, true); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("resume by another business's admin: %v", err)
	}
	if _, err = svc.ResumeRenewal(ctx, otherBiz, outsider, true); err == nil {
		t.Fatal("resume for a business without a subscription accepted")
	}
	// A checkout for a new period is refused while the paid period runs.
	if _, err = svc.Start(ctx, biz, admin, true); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("new checkout during a cancelled but paid period: %v", err)
	}
	if n := auditCount(); n != 0 {
		t.Fatalf("refused attempts were audited: %d", n)
	}

	resumed, err := svc.ResumeRenewal(ctx, biz, admin, true)
	if err != nil || resumed.Status != "active" || !resumed.AutoRenew || resumed.CanResumeRenewal || resumed.NextBillingDate == nil {
		t.Fatalf("resume: %+v %v", resumed, err)
	}
	var sub struct {
		Revoked   *string `db:"auto_renew_revoked_at"`
		Reference string  `db:"consent_reference"`
		Fresh     bool    `db:"fresh"`
		OneYear   bool    `db:"one_year"`
	}
	if err = db.Get(&sub, `SELECT auto_renew_revoked_at::text,consent_reference,
 auto_renew_consent_at > (NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute' AS fresh,
 auto_renew_consent_expires_at > (NOW() AT TIME ZONE 'UTC')+INTERVAL '364 days' AS one_year
 FROM platform_subscriptions WHERE business_id=$1`, biz); err != nil {
		t.Fatal(err)
	}
	if sub.Revoked != nil || !sub.Fresh || !sub.OneYear || !strings.HasPrefix(sub.Reference, "checkbox:"+ConsentVersion+":user:"+admin+":") {
		t.Fatalf("consent not renewed: %+v", sub)
	}
	var entry models.AuditLog
	if err = db.Get(&entry, `SELECT business_id,user_id,action,entity_type,old_value,new_value FROM audit_logs
 WHERE business_id=$1 AND action='resume_platform_auto_renew'`, biz); err != nil {
		t.Fatal(err)
	}
	if entry.UserID == nil || *entry.UserID != admin || entry.EntityType != "platform_subscription" ||
		entry.NewValue["consent_text"] != ConsentText(MonthlyPrice) || entry.NewValue["consent_version"] != ConsentVersion ||
		entry.NewValue["consent_reference"] != sub.Reference || entry.NewValue["consent_at"] == nil || entry.OldValue["status"] != "cancelled" {
		t.Fatalf("audit entry: %+v old=%v new=%v", entry, entry.OldValue, entry.NewValue)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, admin, true); !errors.Is(err, ErrRenewalNotCancelled) || auditCount() != 1 {
		t.Fatalf("second resume: %v (audit %d)", err, auditCount())
	}

	// Once the period ends, the saved card is charged again.
	mustExec(`UPDATE platform_subscriptions SET paid_through=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second',
 auto_renew_consent_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 hour' WHERE business_id='` + biz + `'`)
	if run, err := svc.RunOnce(ctx, 10); err != nil || run.InvoicesCreated != 1 || run.AutopayStarted != 1 || fake.charges != 1 {
		t.Fatalf("renewal after resume: %+v %v charges=%d", run, err, fake.charges)
	}

	// Without a saved card there is nothing to debit next month.
	if err = svc.Cancel(ctx, biz, ""); err != nil {
		t.Fatal(err)
	}
	mustExec(`UPDATE platform_subscriptions SET payment_token_id=NULL WHERE business_id='` + biz + `'`)
	if status, err = svc.Status(ctx, biz); err != nil || status.CanResumeRenewal {
		t.Fatalf("resumable without a card: %+v %v", status, err)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, admin, true); !errors.Is(err, ErrNoSavedPaymentMethod) || !RenewalConflict(err) {
		t.Fatalf("resume without a card: %v", err)
	}

	// After the period ends: 409 that points to a new payment, which works.
	mustExec(`UPDATE platform_subscriptions SET payment_token_id='pt-test',paid_through=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day' WHERE business_id='` + biz + `'`)
	if status, err = svc.Status(ctx, biz); err != nil || status.CanResumeRenewal {
		t.Fatalf("resumable after the period: %+v %v", status, err)
	}
	if _, err = svc.ResumeRenewal(ctx, biz, admin, true); !errors.Is(err, ErrRenewalPeriodEnded) || !RenewalConflict(err) {
		t.Fatalf("resume after the period: %v", err)
	}
	if auditCount() != 1 {
		t.Fatalf("refused resume was audited: %d", auditCount())
	}
	mustExec(`UPDATE platform_invoices SET status='paid',paid_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id='` + biz + `'`)
	checkout, err := svc.Start(ctx, biz, admin, true)
	if err != nil || checkout.Amount != MonthlyPrice {
		t.Fatalf("new payment after the period: %+v %v", checkout, err)
	}
	if status, err = svc.Status(ctx, biz); err != nil || status.Status != "pending" {
		t.Fatalf("status after new checkout: %+v %v", status, err)
	}
}
