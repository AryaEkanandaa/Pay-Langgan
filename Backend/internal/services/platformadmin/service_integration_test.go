package platformadmin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	customerrepo "pay-langgan/internal/repositories/customer"
	identityrepo "pay-langgan/internal/repositories/identity"
	revenuerepo "pay-langgan/internal/repositories/revenue"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	auditsvc "pay-langgan/internal/services/audit"
	billingsvc "pay-langgan/internal/services/billing"
	customersvc "pay-langgan/internal/services/customer"
	identitysvc "pay-langgan/internal/services/identity"
	revenuesvc "pay-langgan/internal/services/revenue"
	"pay-langgan/internal/utils"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"
)

const (
	bizOne   = "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2"
	bizTwo   = "c0b96150-8769-5628-ac16-7eb8a0923c3c"
	adminOne = "00000000-0000-4000-8000-000000000001"
	adminTwo = "00000000-0000-4000-8000-000000000002"
	superOne = "00000000-0000-4000-8000-0000000000a1"
	superTwo = "00000000-0000-4000-8000-0000000000a2"
	invOne   = "00000000-0000-4000-8000-0000000000b1"
	invTwo   = "00000000-0000-4000-8000-0000000000b2"
	chargeID = "00000000-0000-4000-8000-0000000000c1"
)

// testDBs migrates a fresh schema and returns the owner connection plus a
// connection that runs as paylanggan_platform, exactly like the API.
func testDBs(t *testing.T) (owner *database.DB, platform *database.DB) {
	t.Helper()
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("platform_admin_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	base := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	ownerPool, err := sqlx.Connect("postgres", base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ownerPool.Close() })
	owner = &database.DB{DB: ownerPool}
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	platformPool, err := sqlx.Connect("postgres", base+" options='-c role=paylanggan_platform -c app.business_id='")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = platformPool.Close() })
	return owner, &database.DB{DB: platformPool}
}

func seed(t *testing.T, db *database.DB) {
	t.Helper()
	hash, err := utils.HashPassword("Rahasia-123")
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`INSERT INTO businesses(id,name,created_at,updated_at) VALUES ('` + bizOne + `','Toko Satu',NOW(),NOW()),('` + bizTwo + `','Toko Dua',NOW(),NOW())`,
		`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ('` + adminOne + `','` + bizOne + `','Ani','ani@example.invalid','` + hash + `','admin'),
 ('` + adminTwo + `','` + bizTwo + `','Budi','budi@example.invalid','` + hash + `','admin'),
 ('` + superOne + `',NULL,'Super Satu','s1@example.invalid','` + hash + `','super_admin'),
 ('` + superTwo + `',NULL,'Super Dua','s2@example.invalid','` + hash + `','super_admin')`,
		`INSERT INTO services(id,business_id,name) VALUES ('00000000-0000-4000-8000-0000000000d1','` + bizOne + `','Kasir')`,
		`INSERT INTO products(id,service_id,name) VALUES ('00000000-0000-4000-8000-0000000000d2','00000000-0000-4000-8000-0000000000d1','Kasir Pro')`,
		`INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES ('00000000-0000-4000-8000-0000000000d3','00000000-0000-4000-8000-0000000000d2','Bulanan',100000,'monthly')`,
		`INSERT INTO customers(id,business_id,name,email) VALUES ('00000000-0000-4000-8000-0000000000d4','` + bizOne + `','Pelanggan A','a@example.invalid')`,
		`INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,next_billing_date,billing_anchor,billing_cycle)
 VALUES ('00000000-0000-4000-8000-0000000000d5','00000000-0000-4000-8000-0000000000d4','00000000-0000-4000-8000-0000000000d3','active',
 NOW()-INTERVAL '10 days',NOW()+INTERVAL '20 days',NOW()-INTERVAL '10 days','monthly')`,
		`INSERT INTO invoices(id,subscription_id,invoice_number,amount,status,due_date,paid_at)
 VALUES ('00000000-0000-4000-8000-0000000000d6','00000000-0000-4000-8000-0000000000d5','INV-1',100000,'paid',NOW()-INTERVAL '10 days',NOW())`,
		`INSERT INTO payments(id,invoice_id,provider,amount,status,paid_at) VALUES
 ('00000000-0000-4000-8000-0000000000d7','00000000-0000-4000-8000-0000000000d6','manual',100000,'success',NOW())`,
		// Business one owes its first month; business two has an autopay
		// charge the worker could not verify.
		`INSERT INTO platform_subscriptions(business_id,status) VALUES ('` + bizOne + `','pending')`,
		`INSERT INTO platform_subscriptions(business_id,status,billing_anchor,paid_through,next_billing_date)
 VALUES ('` + bizTwo + `','past_due',(NOW() AT TIME ZONE 'UTC')-INTERVAL '40 days',(NOW() AT TIME ZONE 'UTC')-INTERVAL '10 days',(NOW() AT TIME ZONE 'UTC')+INTERVAL '20 days')`,
		`INSERT INTO platform_invoices(id,business_id,period_start,period_end,amount,status,due_date) VALUES
 ('` + invOne + `','` + bizOne + `',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',300000,'pending',(NOW() AT TIME ZONE 'UTC')),
 ('` + invTwo + `','` + bizTwo + `',(NOW() AT TIME ZONE 'UTC')-INTERVAL '10 days',(NOW() AT TIME ZONE 'UTC')+INTERVAL '20 days',300000,'pending',(NOW() AT TIME ZONE 'UTC')-INTERVAL '10 days')`,
		`INSERT INTO platform_autopay_charges(id,invoice_id,reference_id,status,failure_code)
 VALUES ('` + chargeID + `','` + invTwo + `','platform_autopay_test','review_required','unknown_provider_status')`,
	}
	for _, q := range statements {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}
}

func isPermissionDenied(err error) bool {
	var pg *pq.Error
	return errors.As(err, &pg) && pg.Code == "42501"
}

// Run with PLATFORM_BILLING_INTEGRATION=1.
func TestPlatformAdminPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	ctx := context.Background()
	svc := NewService(db, nil)

	t.Run("reads every business but no secrets", func(t *testing.T) {
		rows, total, err := svc.ListBusinesses(ctx, BusinessFilter{})
		if err != nil || total != 2 || len(rows) != 2 {
			t.Fatalf("list: %d %v %v", total, rows, err)
		}
		found, _, err := svc.ListBusinesses(ctx, BusinessFilter{Search: "ani@example"})
		if err != nil || len(found) != 1 || found[0].ID != bizOne || found[0].Customers != 1 || found[0].ActiveSubscriptions != 1 {
			t.Fatalf("search by owner email: %+v %v", found, err)
		}
		if _, err = svc.Business(ctx, bizOne); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Overview(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Repo().Health(ctx); err != nil {
			t.Fatal(err)
		}
		if _, _, err = svc.Repo().BusinessPayments(ctx, bizOne, 1, 20); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Repo().BusinessUsers(ctx, bizOne); err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"autopay", "checkout"} {
			if _, _, err = svc.Repo().Charges(ctx, kind, "", 1, 20); err != nil {
				t.Fatal(kind, err)
			}
		}
		// The business dashboard services run unchanged on this pool.
		if _, _, err = customersvc.NewCustomerService(customerrepo.NewCustomerRepository(db)).GetAll(bizOne, 1, 20, customerrepo.ListFilter{Archived: customerrepo.ArchivedAll}); err != nil {
			t.Fatal("customers:", err)
		}
		if _, _, err = subscriptionrepo.NewSubscriptionRepository(db).FindAllByBusinessID(bizOne, 1, 20, "", ""); err != nil {
			t.Fatal("subscriptions:", err)
		}
		if _, _, err = billingsvc.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db)).List(bizOne, 1, 20, "", ""); err != nil {
			t.Fatal("invoices:", err)
		}
		if _, _, _, err = auditsvc.NewService(auditrepo.NewAuditLogRepository(db)).List(bizOne, auditsvc.Query{}); err != nil {
			t.Fatal("audit:", err)
		}
		if _, err = revenuesvc.NewDashboardService(revenuerepo.NewDashboardRepository(db)).GetSummary(bizOne, models.RoleAdmin); err != nil {
			t.Fatal("dashboard:", err)
		}
		// A Super Admin session check runs on this pool too.
		if _, err = identityrepo.NewAuthRepository(db).SessionState(ctx, superOne, "00000000-0000-4000-8000-0000000000ff"); err != nil {
			t.Fatal("session state:", err)
		}

		var secret string
		if err = db.Get(&secret, `SELECT password FROM users WHERE id=$1`, adminOne); !isPermissionDenied(err) {
			t.Fatalf("password hash readable: %v", err)
		}
		if err = db.Get(&secret, `SELECT encrypted_credentials::text FROM business_payment_gateways LIMIT 1`); !isPermissionDenied(err) {
			t.Fatalf("gateway credentials readable: %v", err)
		}
		if _, err = db.Exec(`UPDATE customers SET name='Diubah' WHERE business_id=$1`, bizOne); !isPermissionDenied(err) {
			t.Fatalf("tenant data writable: %v", err)
		}
		if _, err = db.Exec(`UPDATE businesses SET name='Diubah' WHERE id=$1`, bizOne); !isPermissionDenied(err) {
			t.Fatalf("business name writable: %v", err)
		}
		if _, err = db.Exec(`UPDATE users SET deactivated_at=NOW() WHERE id=$1`, adminOne); err != nil {
			t.Fatal(err)
		}
		var deactivated bool
		if err = owner.Get(&deactivated, `SELECT deactivated_at IS NOT NULL FROM users WHERE id=$1`, adminOne); err != nil || deactivated {
			t.Fatalf("business user changed by the platform role: %v %v", deactivated, err)
		}
	})

	t.Run("suspend blocks sign in and sessions", func(t *testing.T) {
		if _, err := svc.Suspend(ctx, bizOne, "abc", superOne); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("short reason: %v", err)
		}
		d, err := svc.Suspend(ctx, bizOne, "Tagihan belum dibayar", superOne)
		if err != nil || d.Status != models.BusinessStatusSuspended || d.SuspendedAt == nil {
			t.Fatalf("suspend: %+v %v", d, err)
		}
		if _, err = svc.Suspend(ctx, bizOne, "Tagihan belum dibayar", superOne); !errors.Is(err, ErrAlreadySuspended) {
			t.Fatalf("suspend twice: %v", err)
		}
		auth := identitysvc.NewAuthService(identityrepo.NewAuthRepository(owner), &config.Config{})
		var version int
		if err = owner.Get(&version, `SELECT password_version FROM users WHERE id=$1`, adminOne); err != nil {
			t.Fatal(err)
		}
		var sessionOne, sessionTwo string
		if err = owner.Get(&sessionOne, `INSERT INTO user_sessions(user_id,expires_at) VALUES($1,NOW()+INTERVAL '1 hour') RETURNING id`, adminOne); err != nil {
			t.Fatal(err)
		}
		if err = owner.Get(&sessionTwo, `INSERT INTO user_sessions(user_id,expires_at) VALUES($1,NOW()+INTERVAL '1 hour') RETURNING id`, adminTwo); err != nil {
			t.Fatal(err)
		}
		if _, err = auth.Login(models.LoginRequest{Email: "ani@example.invalid", Password: "Rahasia-123"}); !errors.Is(err, identitysvc.ErrBusinessSuspended) {
			t.Fatalf("login of a suspended business: %v", err)
		}
		if err = auth.VerifySession(ctx, adminOne, sessionOne, version); !errors.Is(err, identitysvc.ErrBusinessSuspended) {
			t.Fatalf("session of a suspended business: %v", err)
		}
		if err = auth.VerifySession(ctx, adminTwo, sessionTwo, version); err != nil {
			t.Fatalf("other business affected: %v", err)
		}
		if _, err = svc.Reactivate(ctx, bizOne, superOne); err != nil {
			t.Fatal(err)
		}
		if err = auth.VerifySession(ctx, adminOne, sessionOne, version); err != nil {
			t.Fatalf("session after reactivation: %v", err)
		}
		if _, err = svc.Reactivate(ctx, bizOne, superOne); !errors.Is(err, ErrNotSuspended) {
			t.Fatalf("reactivate twice: %v", err)
		}
		// A deleted business, or a deactivated user, has no session left.
		if _, err = owner.Exec(`UPDATE businesses SET deleted=TRUE WHERE id=$1`, bizOne); err != nil {
			t.Fatal(err)
		}
		if err = auth.VerifySession(ctx, adminOne, sessionOne, version); !errors.Is(err, utils.ErrUnauthorized) {
			t.Fatalf("session of a deleted business: %v", err)
		}
		if _, err = owner.Exec(`UPDATE businesses SET deleted=FALSE WHERE id=$1`, bizOne); err != nil {
			t.Fatal(err)
		}
		if _, err = owner.Exec(`UPDATE users SET deactivated_at=NOW() WHERE id=$1`, adminOne); err != nil {
			t.Fatal(err)
		}
		if err = auth.VerifySession(ctx, adminOne, sessionOne, version); !errors.Is(err, utils.ErrUnauthorized) {
			t.Fatalf("session of a deactivated user: %v", err)
		}
		if _, err = owner.Exec(`UPDATE users SET deactivated_at=NULL WHERE id=$1`, adminOne); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("mark paid, resolve and extend", func(t *testing.T) {
		inv, err := svc.MarkInvoicePaid(ctx, invOne, "Transfer BCA", superOne)
		if err != nil || inv.Status != "paid" || inv.PaidAt == nil {
			t.Fatalf("mark paid: %+v %v", inv, err)
		}
		var sub struct {
			Status      string `db:"status"`
			PaidThrough bool   `db:"paid_through_ok"`
		}
		if err = owner.Get(&sub, `SELECT s.status, s.paid_through = i.period_end AS paid_through_ok
 FROM platform_subscriptions s JOIN platform_invoices i ON i.business_id=s.business_id WHERE i.id=$1`, invOne); err != nil {
			t.Fatal(err)
		}
		if sub.Status != "active" || !sub.PaidThrough {
			t.Fatalf("subscription after manual payment: %+v", sub)
		}
		if _, err = svc.MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrInvoiceNotPending) {
			t.Fatalf("mark paid twice: %v", err)
		}

		if err = svc.ResolveCharge(ctx, chargeID, "maybe", "", superOne); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("unknown outcome: %v", err)
		}
		if err = svc.ResolveCharge(ctx, chargeID, "succeeded", "Dana masuk di dashboard Xendit", superOne); err != nil {
			t.Fatal(err)
		}
		var states struct {
			Charge  string `db:"charge"`
			Invoice string `db:"invoice"`
			Sub     string `db:"sub"`
		}
		if err = owner.Get(&states, `SELECT ac.status AS charge, i.status AS invoice, s.status AS sub
 FROM platform_autopay_charges ac JOIN platform_invoices i ON i.id=ac.invoice_id
 JOIN platform_subscriptions s ON s.business_id=i.business_id WHERE ac.id=$1`, chargeID); err != nil {
			t.Fatal(err)
		}
		if states.Charge != "succeeded" || states.Invoice != "paid" || states.Sub != "active" {
			t.Fatalf("after resolving: %+v", states)
		}
		if err = svc.ResolveCharge(ctx, chargeID, "failed", "", superOne); !errors.Is(err, ErrChargeNotReview) {
			t.Fatalf("resolve twice: %v", err)
		}

		if _, err = svc.Extend(ctx, bizOne, 13, "", superOne); !errors.Is(err, ErrMonths) {
			t.Fatalf("13 months: %v", err)
		}
		var before time.Time
		if err = owner.Get(&before, `SELECT paid_through FROM platform_subscriptions WHERE business_id=$1`, bizOne); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Extend(ctx, bizOne, 2, "Kompensasi gangguan", superOne); err != nil {
			t.Fatal(err)
		}
		var after time.Time
		if err = owner.Get(&after, `SELECT paid_through FROM platform_subscriptions WHERE business_id=$1`, bizOne); err != nil {
			t.Fatal(err)
		}
		if !after.Equal(before.AddDate(0, 2, 0)) {
			t.Fatalf("extend: before %v after %v", before, after)
		}
	})

	t.Run("team", func(t *testing.T) {
		created, err := svc.CreateSuperAdmin(ctx, "Super Tiga", "S3@Example.invalid", superOne)
		if err != nil || created.Password == "" || created.Email != "s3@example.invalid" || created.Role != "super_admin" {
			t.Fatalf("create: %+v %v", created, err)
		}
		if _, err = svc.CreateSuperAdmin(ctx, "Lagi", "ani@example.invalid", superOne); !errors.Is(err, ErrEmailTaken) {
			t.Fatalf("taken email: %v", err)
		}
		if _, err = svc.DeactivateSuperAdmin(ctx, superOne, superOne); !errors.Is(err, ErrDeactivateSelf) {
			t.Fatalf("deactivate self: %v", err)
		}
		if _, err = svc.DeactivateSuperAdmin(ctx, adminOne, superOne); !errors.Is(err, utils.ErrNotFound) {
			t.Fatalf("deactivate a business admin: %v", err)
		}
		for _, id := range []string{created.ID, superTwo} {
			if _, err = svc.DeactivateSuperAdmin(ctx, id, superOne); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = svc.DeactivateSuperAdmin(ctx, superOne, superTwo); !errors.Is(err, ErrLastSuperAdmin) {
			t.Fatalf("last super admin: %v", err)
		}
	})

	t.Run("activity log", func(t *testing.T) {
		entries, total, err := svc.Repo().Activity(ctx, "", 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		actions := map[string]int{}
		for _, e := range entries {
			actions[e.Action]++
			if !auditsvc.PlatformActions[e.Action] {
				t.Fatalf("unregistered action %q", e.Action)
			}
		}
		want := map[string]int{"suspend_business": 1, "reactivate_business": 1, "mark_platform_invoice_paid": 1,
			"resolve_platform_charge": 1, "extend_platform_subscription": 1, "create_super_admin": 1, "deactivate_super_admin": 2}
		for action, n := range want {
			if actions[action] != n {
				t.Fatalf("%s recorded %d times, want %d (all: %v, total %d)", action, actions[action], n, actions, total)
			}
		}
		one, _, err := svc.Repo().Activity(ctx, bizOne, 1, 50)
		if err != nil || len(one) != 4 || one[0].BusinessName == nil || *one[0].BusinessName != "Toko Satu" || one[0].ActorName == nil {
			t.Fatalf("activity for one business: %d %v", len(one), err)
		}
		// Refused attempts leave nothing behind.
		var tenantRows int
		if err = owner.Get(&tenantRows, `SELECT COUNT(*) FROM audit_logs`); err != nil || tenantRows != 0 {
			t.Fatalf("console wrote to the business activity log: %d %v", tenantRows, err)
		}
	})
}

// Run with PLATFORM_BILLING_INTEGRATION=1. Marking an invoice paid waits only
// for a pending charge or one just sent to Xendit; an older "creating" charge
// is handed to review, where ResolveCharge closes it.
func TestMarkPaidWithUnsettledChargePostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	ctx := context.Background()
	svc := NewService(db, nil)
	const stuck = "00000000-0000-4000-8000-0000000000c2"
	set := func(q string) {
		t.Helper()
		if _, err := owner.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	set(`INSERT INTO platform_autopay_charges(id,invoice_id,reference_id,status) VALUES ('` + stuck + `','` + invOne + `','platform_autopay_stuck','pending')`)
	if _, err := svc.MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrChargeInFlight) {
		t.Fatalf("pending charge: %v", err)
	}
	set(`UPDATE platform_autopay_charges SET status='creating' WHERE id='` + stuck + `'`)
	if _, err := svc.MarkInvoicePaid(ctx, invOne, "", superOne); !errors.Is(err, ErrChargeInFlight) {
		t.Fatalf("fresh creating charge: %v", err)
	}
	set(`UPDATE platform_autopay_charges SET created_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '6 minutes' WHERE id='` + stuck + `'`)
	inv, err := svc.MarkInvoicePaid(ctx, invOne, "Transfer BCA", superOne)
	if err != nil || inv.Status != "paid" {
		t.Fatalf("old creating charge blocked the payment: %+v %v", inv, err)
	}
	var charge struct {
		Status string  `db:"status"`
		Code   *string `db:"failure_code"`
	}
	if err = owner.Get(&charge, `SELECT status, failure_code FROM platform_autopay_charges WHERE id=$1`, stuck); err != nil {
		t.Fatal(err)
	}
	if charge.Status != "review_required" || charge.Code == nil || *charge.Code != "charge_outcome_uncertain" {
		t.Fatalf("old creating charge after manual payment: %+v", charge)
	}
	if err = svc.ResolveCharge(ctx, stuck, "failed", "Tidak ada debit di dashboard Xendit", superOne); err != nil {
		t.Fatal(err)
	}
	if err = owner.Get(&charge, `SELECT status, failure_code FROM platform_autopay_charges WHERE id=$1`, stuck); err != nil || charge.Status != "failed" {
		t.Fatalf("resolve: %+v %v", charge, err)
	}
}
