package platformbilling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

type fakeProvider struct {
	sessions map[string]*provider.XenditSessionResponse
	charges  int
}

func (f *fakeProvider) VerifyCallbackToken(token string) bool { return token == "test-token" }
func (f *fakeProvider) CreatePlatformComponentsSession(_ context.Context, r provider.PlatformComponentsRequest) (*provider.XenditSessionResponse, error) {
	s := &provider.XenditSessionResponse{PaymentSessionID: "ps-test", ReferenceID: r.ReferenceID, Amount: r.Amount, Currency: "IDR", Mode: "COMPONENTS", Status: "ACTIVE", ComponentsSDKKey: "sdk-test", ExpiresAt: time.Now().Add(time.Hour)}
	f.sessions[s.PaymentSessionID] = s
	return s, nil
}
func (f *fakeProvider) GetCardSession(_ context.Context, id, reference string) (*provider.XenditSessionResponse, error) {
	s := f.sessions[id]
	if s == nil || s.ReferenceID != reference {
		return nil, fmt.Errorf("session not found")
	}
	return s, nil
}
func (f *fakeProvider) GetHostedSession(_ context.Context, id string) (*provider.XenditSessionResponse, error) {
	return f.sessions[id], nil
}
func (f *fakeProvider) CancelHostedSession(_ context.Context, id, reference string) (*provider.XenditSessionResponse, error) {
	s := f.sessions[id]
	if s == nil || s.ReferenceID != reference || s.Status != "ACTIVE" {
		return nil, fmt.Errorf("session cannot be cancelled")
	}
	s.Status = "CANCELED"
	return s, nil
}
func (f *fakeProvider) CreateRecurringCharge(_ context.Context, r provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error) {
	f.charges++
	return &provider.RecurringChargeResponse{PaymentRequestID: "pr-test", ReferenceID: r.ReferenceID, Currency: "IDR", Amount: r.Amount, Status: "SUCCEEDED", PaymentID: "py-renewal"}, nil
}
func (f *fakeProvider) GetRecurringCharge(_ context.Context, _ string) (*provider.RecurringChargeResponse, error) {
	return nil, fmt.Errorf("unexpected poll")
}

// platformTestDB runs every migration in a fresh schema that is dropped when
// the test ends.
func platformTestDB(t *testing.T) *database.DB {
	t.Helper()
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("platform_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s", cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	db := &database.DB{DB: pool}
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(raw), "-- +goose Down")[0]
		if _, err := db.Exec(up); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	return db
}

func TestPlatformCheckoutAndRenewalPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2','One'),('c0b96150-8769-5628-ac16-7eb8a0923c3c','Two');
INSERT INTO users(id,business_id,name,email,password,role) VALUES ('00000000-0000-4000-8000-000000000001','88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2','Owner','owner@example.com','unused','admin')`); err != nil {
		t.Fatal(err)
	}
	fake := &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}
	svc, err := NewService(db, fake, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.Start(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2", "00000000-0000-4000-8000-000000000001", false); err == nil {
		t.Fatal("checkout without consent accepted")
	}
	// A deactivated admin cannot start a checkout with a token issued earlier.
	if _, err := db.Exec(`UPDATE users SET deactivated_at=NOW() WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2", "00000000-0000-4000-8000-000000000001", true); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("deactivated admin started a checkout: %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET deactivated_at=NULL WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil {
		t.Fatal(err)
	}
	checkout, err := svc.Start(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2", "00000000-0000-4000-8000-000000000001", true)
	if err != nil {
		t.Fatal(err)
	}
	if checkout.Amount != MonthlyPrice || checkout.Mode != "COMPONENTS" || checkout.ComponentsSDKKey == "" {
		t.Fatalf("invalid checkout: %+v", checkout)
	}
	var link *string
	if err := db.Get(&link, `SELECT payment_link_url FROM platform_checkout_sessions WHERE invoice_id=$1`, checkout.InvoiceID); err != nil || link != nil {
		t.Fatalf("embedded checkout stored a redirect link: %v %v", link, err)
	}
	resumed, err := svc.Resume(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2")
	if err != nil || resumed.PaymentSessionID != checkout.PaymentSessionID || resumed.ComponentsSDKKey == "" {
		t.Fatalf("cannot resume checkout: %+v %v", resumed, err)
	}
	if _, err := svc.Resume(ctx, "c0b96150-8769-5628-ac16-7eb8a0923c3c"); err == nil {
		t.Fatal("cross tenant resume accepted")
	}
	if _, err := svc.Start(ctx, "c0b96150-8769-5628-ac16-7eb8a0923c3c", "00000000-0000-4000-8000-000000000001", true); err == nil {
		t.Fatal("cross tenant checkout accepted")
	}
	var reference string
	if err := db.Get(&reference, `SELECT reference_id FROM platform_checkout_sessions WHERE invoice_id=$1`, checkout.InvoiceID); err != nil {
		t.Fatal(err)
	}
	event, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "data": map[string]any{
		"payment_session_id": "ps-test", "reference_id": reference, "status": "COMPLETED", "currency": "IDR", "amount": MonthlyPrice, "payment_id": "py-initial", "payment_token_id": "pt-test"}})
	if err := svc.Webhook(ctx, "wrong", event); err == nil {
		t.Fatal("wrong callback token accepted")
	}
	if err := svc.Webhook(ctx, "test-token", event); err != nil {
		t.Fatal(err)
	}
	if err := svc.Webhook(ctx, "test-token", event); err != nil {
		t.Fatal("duplicate webhook:", err)
	}
	status, err := svc.Status(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2")
	if err != nil || status.Status != "active" || !status.AutoRenew {
		t.Fatalf("invalid paid status: %+v %v", status, err)
	}
	other, err := svc.Status(ctx, "c0b96150-8769-5628-ac16-7eb8a0923c3c")
	if err != nil || other.Status != "not_subscribed" {
		t.Fatalf("tenant data leaked: %+v %v", other, err)
	}
	// Advance only the test clock fields; the worker still uses real UTC time.
	if _, err := db.Exec(`UPDATE platform_subscriptions SET billing_anchor=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 month'+INTERVAL '1 hour',
paid_through=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second',
next_billing_date=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second',
auto_renew_consent_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '2 months' WHERE business_id='88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2'`); err != nil {
		t.Fatal(err)
	}
	first, err := svc.RunOnce(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if first.InvoicesCreated != 1 || first.AutopayStarted != 1 || fake.charges != 1 {
		t.Fatalf("renewal failed: %+v charges=%d", first, fake.charges)
	}
	second, err := svc.RunOnce(ctx, 10)
	if err != nil || second.InvoicesCreated != 0 || second.AutopayStarted != 0 || fake.charges != 1 {
		t.Fatalf("renewal duplicated: %+v err=%v charges=%d", second, err, fake.charges)
	}
	var paid int
	if err := db.Get(&paid, `SELECT count(*) FROM platform_invoices WHERE business_id='88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2' AND status='paid'`); err != nil {
		t.Fatal(err)
	}
	if paid != 2 {
		t.Fatalf("expected two paid invoices, got %d", paid)
	}
	if err := svc.Cancel(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2", ""); err != nil {
		t.Fatal(err)
	}
	status, err = svc.Status(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2")
	if err != nil || status.Status != "cancelled" || status.AutoRenew {
		t.Fatalf("cancellation failed: %+v %v", status, err)
	}
	if _, err := db.Exec(`UPDATE platform_subscriptions SET paid_through=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day' WHERE business_id='88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2'`); err != nil {
		t.Fatal(err)
	}
	// After a cancelled period ends, the next invoice is issued for manual
	// payment (the grace period starts) but the card is never debited.
	afterCancel, err := svc.RunOnce(ctx, 10)
	if err != nil || afterCancel.InvoicesCreated != 1 || afterCancel.AutopayStarted != 0 || fake.charges != 1 {
		t.Fatalf("debit after cancellation: %+v err=%v charges=%d", afterCancel, err, fake.charges)
	}
	status, err = svc.Status(ctx, "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2")
	if err != nil || status.Status != "past_due" || status.GraceEndsAt == nil || status.PendingInvoice == nil {
		t.Fatalf("cancelled period end: %+v %v", status, err)
	}
	again, err := svc.RunOnce(ctx, 10)
	if err != nil || again.AutopayStarted != 0 || fake.charges != 1 {
		t.Fatalf("debit after cancelled period: %+v err=%v charges=%d", again, err, fake.charges)
	}
}
