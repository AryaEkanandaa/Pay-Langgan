package payment_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// Run with PAYMENT_INTEGRATION=1. T-C: a cancellation by sales is a request
// an admin approves (the subscription is cancelled) or rejects (it keeps
// running); an admin's direct cancel closes the open request. Runs on the
// tenant pool, so RLS and grants of pricing_approvals are exercised too.
func TestSubscriptionCancelApprovalPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz    = "b4e3c702-c7fa-595f-a950-3a764254372b"
		first  = "00000000-0000-4000-8000-000000000001" // from paymentTestDB: active subscription
		second = "00000000-0000-4000-8000-000000000031"
		third  = "00000000-0000-4000-8000-000000000032"
		admin  = "00000000-0000-4000-8000-000000000101"
		sales  = "00000000-0000-4000-8000-000000000102"
	)
	var customerID string
	if err := db.Get(&customerID, `SELECT customer_id FROM subscriptions WHERE id=$1`, first); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@cancel.invalid','unused','admin'),($2,$3,'Sales','sales@cancel.invalid','unused','sales')`, []any{admin, sales, biz}},
		{`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, []any{biz}},
		{`INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES
 ($1,$3,'00000000-0000-4000-8000-000000000001','active',NOW()),($2,$3,'00000000-0000-4000-8000-000000000001','paused',NOW())`, []any{second, third, customerID}},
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
	subs := subscriptionsvc.NewSubscriptionService(tenant, subscriptionrepo.NewSubscriptionRepository(tenant), subscriptionrepo.NewSubscriptionAddOnRepository(tenant),
		subscriptionrepo.NewSubscriptionCouponRepository(tenant), auditrepo.NewAuditLogRepository(tenant), planRepo, productRepo,
		serviceRepo, addOnRepo, couponRepo, customerrepo.NewCustomerRepository(tenant), billingrepo.NewInvoiceRepository(tenant))
	approvals := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(tenant), planRepo, addOnRepo, couponRepo,
		catalogsvc.NewPlanService(planRepo, productRepo), catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo), couponsvc.NewCouponService(couponRepo))
	ctx := context.Background()

	countAudit := func(action string) int {
		var n int
		if err := db.Get(&n, `SELECT count(*) FROM audit_logs WHERE business_id=$1 AND action=$2`, biz, action); err != nil {
			t.Fatal(err)
		}
		return n
	}
	status := func(id string) string {
		var s string
		if err := db.Get(&s, `SELECT status FROM subscriptions WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		return s
	}
	pendingRequest := func() models.PricingApproval {
		t.Helper()
		list, total, err := approvals.List(biz, models.ApprovalPending, 1, 20)
		if err != nil || total != 1 {
			t.Fatalf("pending requests: %+v %d %v", list, total, err)
		}
		return list[0]
	}

	// Sales asks: the subscription keeps running and shows the open request.
	detail, err := subs.RequestCancel(first, biz, "pindah vendor", sales)
	if err != nil || detail.Status != "active" || !detail.PendingCancellation {
		t.Fatalf("request cancel: %+v %v", detail, err)
	}
	if _, err = subs.RequestCancel(first, biz, "", sales); !errors.Is(err, subscriptionsvc.ErrCancelPending) {
		t.Fatalf("second request: %v", err)
	}
	list, _, err := subs.List(biz, 1, 20, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.PendingCancellation != (s.ID == first) {
			t.Fatalf("list pending flag: %s %v", s.ID, s.PendingCancellation)
		}
	}
	request := pendingRequest()
	if request.EntityType != models.PricingEntitySubscription || request.Change.Kind != models.PricingChangeCancel ||
		request.EntityName == nil || !strings.Contains(*request.EntityName, " · ") || request.RequestedByName == nil || *request.RequestedByName != "Sales" {
		t.Fatalf("cancel request: %+v", request)
	}
	if countAudit("request_subscription_cancel") != 1 {
		t.Fatalf("request audit: %d", countAudit("request_subscription_cancel"))
	}

	// Rejected: nothing changes and sales may ask again.
	if rejected, err := approvals.Reject(ctx, request.ID, biz, admin); err != nil || rejected.Status != models.ApprovalRejected {
		t.Fatalf("reject: %+v %v", rejected, err)
	}
	if status(first) != "active" || countAudit("reject_subscription_cancel") != 1 || countAudit("reject_pricing_change") != 0 {
		t.Fatalf("after reject: %s %d", status(first), countAudit("reject_subscription_cancel"))
	}
	if detail, err = subs.GetDetail(first, biz); err != nil || detail.PendingCancellation {
		t.Fatalf("detail after reject: %+v %v", detail, err)
	}

	// Approved: cancelled with the reason sales gave, logged like a cancel.
	if _, err = subs.RequestCancel(first, biz, "pindah vendor", sales); err != nil {
		t.Fatal(err)
	}
	request = pendingRequest()
	if approved, err := approvals.Approve(ctx, request.ID, biz, admin); err != nil || approved.Status != models.ApprovalApproved {
		t.Fatalf("approve: %+v %v", approved, err)
	}
	var row struct {
		Status string  `db:"status"`
		Ended  bool    `db:"ended"`
		Reason *string `db:"reason"`
	}
	if err = db.Get(&row, `SELECT status, end_date IS NOT NULL AS ended, meta->>'cancel_reason' AS reason FROM subscriptions WHERE id=$1`, first); err != nil {
		t.Fatal(err)
	}
	if row.Status != "cancelled" || !row.Ended || row.Reason == nil || *row.Reason != "pindah vendor" {
		t.Fatalf("approved cancel: %+v", row)
	}
	if countAudit("approve_subscription_cancel") != 1 || countAudit("cancel_subscription") != 1 || countAudit("approve_pricing_change") != 0 {
		t.Fatalf("approve audit: approve=%d cancel=%d", countAudit("approve_subscription_cancel"), countAudit("cancel_subscription"))
	}
	if _, err = approvals.Approve(ctx, request.ID, biz, admin); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("approved twice: %v", err)
	}
	if _, err = subs.RequestCancel(first, biz, "", sales); err == nil {
		t.Fatal("request on a cancelled subscription accepted")
	}

	// An admin cancelling directly closes the open request.
	if _, err = subs.RequestCancel(second, biz, "", sales); err != nil {
		t.Fatal(err)
	}
	request = pendingRequest()
	if _, err = subs.Cancel(second, biz, admin, "langsung"); err != nil {
		t.Fatal(err)
	}
	closed, err := pricingrepo.NewApprovalRepository(tenant).FindByID(request.ID, biz)
	if err != nil || closed.Status != models.ApprovalApproved || closed.DecidedBy == nil || *closed.DecidedBy != admin {
		t.Fatalf("closed by direct cancel: %+v %v", closed, err)
	}

	// Cancelled another way while waiting: the request can only be rejected.
	if _, err = subs.RequestCancel(third, biz, "", sales); err != nil {
		t.Fatal(err)
	}
	request = pendingRequest()
	if _, err = db.Exec(`UPDATE subscriptions SET status='cancelled' WHERE id=$1`, third); err != nil {
		t.Fatal(err)
	}
	if _, err = approvals.Approve(ctx, request.ID, biz, admin); !errors.Is(err, utils.ErrConflict) || !strings.Contains(pricingsvc.Message(err, ""), "tidak bisa dibatalkan") {
		t.Fatalf("approve on a cancelled subscription: %v", err)
	}
	if _, err = approvals.Reject(ctx, request.ID, biz, admin); err != nil {
		t.Fatal(err)
	}

	// A subscription request cannot be filed through the price endpoint.
	if _, err = approvals.Request(biz, models.CreatePricingApprovalRequest{EntityType: models.PricingEntitySubscription, EntityID: second, After: []byte(`{"status":"cancelled"}`)}, sales); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("subscription via price endpoint: %v", err)
	}
}
