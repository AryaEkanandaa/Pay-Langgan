package payment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	pricingsvc "pay-langgan/internal/services/pricing"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"
)

// Run with PAYMENT_INTEGRATION=1. Cancelling a subscription cancels its
// unpaid invoices (so they can no longer be paid or marked paid), their
// queued emails and unused checkout links, and gives coupon uses back when
// the subscription never started. A payment in progress refuses the whole
// cancellation. The same holds when an admin approves a cancellation sales
// asked for. Runs on the tenant pool, so RLS and grants are exercised.
func TestSubscriptionCancelVoidsUnpaidInvoicesPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz      = "b4e3c702-c7fa-595f-a950-3a764254372b"
		customer = "00000000-0000-4000-8000-000000000001"
		plan     = "00000000-0000-4000-8000-000000000001"
		coupon   = "00000000-0000-4000-8000-000000000071"
		pending  = "00000000-0000-4000-8000-000000000041" // never paid, has a coupon
		busy     = "00000000-0000-4000-8000-000000000042" // payment in progress
		asked    = "00000000-0000-4000-8000-000000000043" // cancelled through an approval
		admin    = "00000000-0000-4000-8000-000000000111"
		sales    = "00000000-0000-4000-8000-000000000112"
	)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@void.invalid','unused','admin'),($2,$3,'Sales','sales@void.invalid','unused','sales')`, []any{admin, sales, biz}},
		{`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, []any{biz}},
		{`INSERT INTO coupons(id,business_id,code,discount_type,discount_value,duration,used_count) VALUES($1,$2,'VOIDTEST','percentage',10,'once',1)`, []any{coupon, biz}},
		{`INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES
 ($1,$4,$5,'pending',NOW()),($2,$4,$5,'active',NOW()),($3,$4,$5,'active',NOW())`, []any{pending, busy, asked, customer, plan}},
		{`INSERT INTO subscription_coupons(subscription_id,coupon_id,duration) VALUES($1,$2,'once')`, []any{pending, coupon}},
		{`INSERT INTO invoices(id,subscription_id,invoice_number,amount,status) VALUES
 ('00000000-0000-4000-8000-000000000051',$1,'INV-VOID-OPEN',135000,'pending'),
 ('00000000-0000-4000-8000-000000000052',$1,'INV-VOID-PAID',150000,'paid'),
 ('00000000-0000-4000-8000-000000000053',$2,'INV-VOID-BUSY',150000,'pending'),
 ('00000000-0000-4000-8000-000000000054',$3,'INV-VOID-ASKED',150000,'pending')`, []any{pending, busy, asked}},
		{`INSERT INTO email_deliveries(event_type,invoice_id,subscription_id,business_id,business_name,customer_name,recipient,settings,public_token)
 VALUES('invoice_issued','00000000-0000-4000-8000-000000000051',$1,$2,'Studio Test','Alya','alya@example.invalid','{}','queued-token-for-void-test')`, []any{pending, biz}},
		{`INSERT INTO checkout_sessions(invoice_id,provider,reference_id,public_token_hash,status,expires_at)
 VALUES('00000000-0000-4000-8000-000000000051','xendit','void-unused-link','void-test-hash','created',(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 day')`, nil},
		{`INSERT INTO payments(invoice_id,provider,amount,status) VALUES('00000000-0000-4000-8000-000000000053','xendit',150000,'pending')`, nil},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_tenant -c app.business_id=%s'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, biz)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := &database.DB{DB: pool}
	planRepo, addOnRepo, couponRepo := catalogrepo.NewPlanRepository(tenant), catalogrepo.NewAddOnRepository(tenant), couponrepo.NewCouponRepository(tenant)
	productRepo, serviceRepo := catalogrepo.NewProductRepository(tenant), catalogrepo.NewServiceRepository(tenant)
	invoiceRepo := billingrepo.NewInvoiceRepository(tenant)
	subs := subscriptionsvc.NewSubscriptionService(tenant, subscriptionrepo.NewSubscriptionRepository(tenant), subscriptionrepo.NewSubscriptionAddOnRepository(tenant),
		subscriptionrepo.NewSubscriptionCouponRepository(tenant), auditrepo.NewAuditLogRepository(tenant), planRepo, productRepo,
		serviceRepo, addOnRepo, couponRepo, customerrepo.NewCustomerRepository(tenant), invoiceRepo)
	approvals := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(tenant), planRepo, addOnRepo, couponRepo,
		catalogsvc.NewPlanService(planRepo, productRepo), catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo), couponsvc.NewCouponService(couponRepo))

	str := func(query string, args ...any) string {
		t.Helper()
		var s string
		if err := db.Get(&s, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return s
	}
	invoiceStatus := func(number string) string {
		return str(`SELECT status FROM invoices WHERE invoice_number=$1`, number)
	}

	// Direct cancel of a subscription that never started.
	if _, err := subs.Cancel(pending, biz, admin, "salah input"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := str(`SELECT status FROM subscriptions WHERE id=$1`, pending); got != "cancelled" {
		t.Fatalf("subscription: %s", got)
	}
	if invoiceStatus("INV-VOID-OPEN") != "cancelled" || invoiceStatus("INV-VOID-PAID") != "paid" {
		t.Fatalf("invoices: open=%s paid=%s", invoiceStatus("INV-VOID-OPEN"), invoiceStatus("INV-VOID-PAID"))
	}
	if got := str(`SELECT status||'/'||COALESCE(last_error,'') FROM email_deliveries WHERE public_token='queued-token-for-void-test'`); got != "cancelled/invoice_not_pending" {
		t.Fatalf("queued email: %s", got)
	}
	if got := str(`SELECT status FROM checkout_sessions WHERE reference_id='void-unused-link'`); got != "cancelled" {
		t.Fatalf("checkout link: %s", got)
	}
	if got := str(`SELECT used_count::text FROM coupons WHERE id=$1`, coupon); got != "0" {
		t.Fatalf("coupon uses: %s", got)
	}
	if got := str(`SELECT new_value->'cancelled_invoices'->>0 FROM audit_logs WHERE action='cancel_subscription' AND entity_id=$1`, pending); got != "INV-VOID-OPEN" {
		t.Fatalf("audit label: %s", got)
	}
	// The cancelled invoice can no longer be marked paid.
	tx, err := tenant.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	_, updated, err := invoiceRepo.MarkPaid(tx, "00000000-0000-4000-8000-000000000051", biz)
	_ = tx.Rollback()
	if err != nil || updated {
		t.Fatalf("mark paid after cancel: updated=%v err=%v", updated, err)
	}

	// A payment in progress refuses the cancellation and changes nothing.
	_, err = subs.Cancel(busy, biz, admin, "")
	if !errors.Is(err, utils.ErrConflict) || !subscriptionrepo.IsPaymentInProgress(err) {
		t.Fatalf("cancel with payment in progress: %v", err)
	}
	if got := str(`SELECT status FROM subscriptions WHERE id=$1`, busy); got != "active" || invoiceStatus("INV-VOID-BUSY") != "pending" {
		t.Fatalf("after refused cancel: sub=%s invoice=%s", got, invoiceStatus("INV-VOID-BUSY"))
	}

	// An approved request from sales cancels the unpaid invoice too.
	if _, err := subs.RequestCancel(asked, biz, "tutup usaha", sales); err != nil {
		t.Fatalf("request cancel: %v", err)
	}
	list, _, err := approvals.List(biz, models.ApprovalPending, 1, 20)
	if err != nil || len(list) != 1 {
		t.Fatalf("pending requests: %+v %v", list, err)
	}
	if _, err := approvals.Approve(context.Background(), list[0].ID, biz, admin); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if got := str(`SELECT status FROM subscriptions WHERE id=$1`, asked); got != "cancelled" || invoiceStatus("INV-VOID-ASKED") != "cancelled" {
		t.Fatalf("after approval: sub=%s invoice=%s", got, invoiceStatus("INV-VOID-ASKED"))
	}
}
