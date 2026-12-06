package payment_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	paymentrepo "pay-langgan/internal/repositories/payment"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	payment "pay-langgan/internal/services/payment"
	pricingsvc "pay-langgan/internal/services/pricing"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. Phase 4.1: money changes made by sales wait
// for an admin; coupons created by sales cannot be used until approved.
func TestPricingApprovalsPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz     = "b4e3c702-c7fa-595f-a950-3a764254372b"
		plan    = "00000000-0000-4000-8000-000000000001"
		addOnID = "00000000-0000-4000-8000-000000000011"
		admin   = "00000000-0000-4000-8000-000000000101"
		sales   = "00000000-0000-4000-8000-000000000102"
	)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@pricing.invalid','unused','admin'),($2,$3,'Sales','sales@pricing.invalid','unused','sales')`, []any{admin, sales, biz}},
		{`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, []any{biz}},
		{`INSERT INTO add_ons(id,service_id,name,price,billing_cycle) VALUES($1,'00000000-0000-4000-8000-000000000001','Seats',25000,'monthly')`, []any{addOnID}},
		{`INSERT INTO product_add_ons(product_id,add_on_id) VALUES('00000000-0000-4000-8000-000000000001',$1)`, []any{addOnID}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	planRepo, addOnRepo := catalogrepo.NewPlanRepository(db), catalogrepo.NewAddOnRepository(db)
	productRepo, serviceRepo, couponRepo := catalogrepo.NewProductRepository(db), catalogrepo.NewServiceRepository(db), couponrepo.NewCouponRepository(db)
	plans := catalogsvc.NewPlanService(planRepo, productRepo)
	addOns := catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo)
	coupons := couponsvc.NewCouponService(couponRepo)
	svc := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(db), planRepo, addOnRepo, couponRepo, plans, addOns, coupons)
	preview := subscriptionsvc.NewSubscriptionPricingService(db, planRepo, addOnRepo, couponRepo)
	ctx := context.Background()

	gateway, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), gateway, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	site, err := merchant.CreateEmbedSite(ctx, biz, payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var publicPlan string
	if err = db.Get(&publicPlan, `SELECT public_id FROM plans WHERE id=$1`, plan); err != nil {
		t.Fatal(err)
	}
	countAudit := func(action string) int {
		var n int
		if err := db.Get(&n, `SELECT count(*) FROM audit_logs WHERE business_id=$1 AND action=$2`, biz, action); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// A coupon created by sales is pending and unusable everywhere.
	coupon, approval, err := svc.CreateCoupon(biz, models.CreateCouponRequest{Code: "SALES10", DiscountType: "percentage", DiscountValue: 10}, sales)
	if err != nil || coupon.ApprovalStatus != models.ApprovalPending || approval == nil || approval.EntityID == nil || *approval.EntityID != coupon.ID {
		t.Fatalf("sales coupon: %+v %+v %v", coupon, approval, err)
	}
	if countAudit("create_coupon") != 1 || countAudit("request_pricing_change") != 1 {
		t.Fatalf("sales coupon audit: create=%d request=%d", countAudit("create_coupon"), countAudit("request_pricing_change"))
	}
	if _, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "SALES10"); !errors.Is(err, payment.ErrCouponUnavailable) {
		t.Fatalf("embed quote accepted pending coupon: %v", err)
	}
	order := payment.MerchantOrderRequest{ExternalOrderID: "pending-coupon", PlanID: plan, CouponCode: "SALES10"}
	order.Customer.Name, order.Customer.Email, order.Customer.Mobile = "Buyer", "buyer@pricing.invalid", "+628123456789"
	if _, err = merchant.CreateOrder(ctx, biz, order); !errors.Is(err, payment.ErrCouponUnavailable) {
		t.Fatalf("merchant order accepted pending coupon: %v", err)
	}
	if _, err = preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: plan, CouponCode: "SALES10"}); !errors.Is(err, models.ErrCouponUnusable) {
		t.Fatalf("dashboard preview accepted pending coupon: %v", err)
	}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	if err = couponRepo.IncrementUsageTx(tx, coupon.ID, biz); !errors.Is(err, couponrepo.ErrUsageLimit) {
		t.Fatalf("usage counted on pending coupon: %v", err)
	}
	tx.Rollback()

	// Editing the pending coupon keeps its request in step; approving it makes it usable.
	edited, editApproval, err := svc.UpdateCoupon(coupon.ID, biz, models.UpdateCouponRequest{DiscountValue: 15}, sales)
	if err != nil || editApproval != nil || edited.DiscountValue != 15 || edited.ApprovalStatus != models.ApprovalPending {
		t.Fatalf("edit pending coupon: %+v %+v %v", edited, editApproval, err)
	}
	pending, total, err := svc.List(biz, models.ApprovalPending, 1, 20)
	if err != nil || total != 1 || string(pending[0].Change.After) == "" || pending[0].RequestedByName == nil || *pending[0].RequestedByName != "Sales" {
		t.Fatalf("pending list: %+v %d %v", pending, total, err)
	}
	var after models.CouponPricing
	if err = json.Unmarshal(pending[0].Change.After, &after); err != nil || after.DiscountValue != 15 {
		t.Fatalf("request not refreshed: %s %v", pending[0].Change.After, err)
	}
	decided, err := svc.Approve(ctx, approval.ID, biz, admin)
	if err != nil || decided.Status != models.ApprovalApproved || decided.DecidedByName == nil || *decided.DecidedByName != "Admin" || decided.DecidedAt == nil {
		t.Fatalf("approve coupon: %+v %v", decided, err)
	}
	if _, err = svc.Approve(ctx, approval.ID, biz, admin); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("approved twice: %v", err)
	}
	quote, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "SALES10")
	if err != nil || quote.Amount != 127500 {
		t.Fatalf("approved coupon quote: %+v %v", quote, err)
	}

	// Sales changes a plan's name and price: the name applies now, the price waits.
	trial := 3
	updated, planApproval, err := svc.UpdatePlan(plan, biz, models.UpdatePlanRequest{Name: "Pro Baru", Price: 99000, BillingCycle: "monthly", TrialDays: &trial}, sales)
	if err != nil || planApproval == nil || updated.Name != "Pro Baru" || updated.Price != 150000 || updated.TrialDays != 0 || !updated.PendingPricing {
		t.Fatalf("sales plan update: %+v %+v %v", updated, planApproval, err)
	}
	if _, _, err = svc.UpdatePlan(plan, biz, models.UpdatePlanRequest{Price: 1000}, sales); !errors.Is(err, utils.ErrConflict) || pricingsvc.Message(err, "") == "" {
		t.Fatalf("second pending request: %v", err)
	}
	// A name-only change by sales is not a pricing request.
	if _, none, err := svc.UpdatePlan(plan, biz, models.UpdatePlanRequest{Name: "Pro Lagi"}, sales); err != nil || none != nil {
		t.Fatalf("name only: %+v %v", none, err)
	}
	if _, err = svc.Approve(ctx, planApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	current, err := plans.GetByID(plan, biz)
	if err != nil || current.Price != 99000 || current.TrialDays != 3 || current.Name != "Pro Lagi" || current.PendingPricing {
		t.Fatalf("approved plan: %+v %v", current, err)
	}
	if countAudit("approve_pricing_change") != 2 {
		t.Fatalf("approve audit entries: %d", countAudit("approve_pricing_change"))
	}

	// An admin change after the request makes it stale: it cannot be approved, only rejected.
	_, addOnApproval, err := svc.UpdateAddOn(addOnID, biz, models.UpdateAddOnRequest{Price: 30000}, sales)
	if err != nil || addOnApproval == nil {
		t.Fatalf("sales add-on price: %+v %v", addOnApproval, err)
	}
	if _, err = addOns.Update(addOnID, biz, models.UpdateAddOnRequest{Price: 27000}, admin); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Approve(ctx, addOnApproval.ID, biz, admin); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("stale approval applied: %v", err)
	}
	if rejected, err := svc.Reject(ctx, addOnApproval.ID, biz, admin); err != nil || rejected.Status != models.ApprovalRejected {
		t.Fatalf("reject add-on: %+v %v", rejected, err)
	}
	if a, _ := addOns.GetByID(addOnID, biz); a.Price != 27000 || a.PendingPricing {
		t.Fatalf("rejected add-on changed: %+v", a)
	}

	// A discount change to an approved coupon waits; the code changes now.
	moved, couponApproval, err := svc.UpdateCoupon(coupon.ID, biz, models.UpdateCouponRequest{Code: "SALES15", DiscountValue: 50}, sales)
	if err != nil || couponApproval == nil || moved.Code != "SALES15" || moved.DiscountValue != 15 || !moved.PendingPricing {
		t.Fatalf("approved coupon change: %+v %+v %v", moved, couponApproval, err)
	}
	if _, err = svc.Approve(ctx, couponApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if c, _ := coupons.GetByID(coupon.ID, biz); c.DiscountValue != 50 || c.PendingPricing {
		t.Fatalf("approved discount: %+v", c)
	}

	// A rejected new coupon stays unusable and can only be deleted.
	rejectedCoupon, rejectedApproval, err := svc.CreateCoupon(biz, models.CreateCouponRequest{Code: "NOPE", DiscountType: "fixed", DiscountValue: 5000}, sales)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Reject(ctx, rejectedApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if c, _ := coupons.GetByID(rejectedCoupon.ID, biz); c.ApprovalStatus != models.ApprovalRejected {
		t.Fatalf("rejected coupon status: %+v", c)
	}
	if _, err = coupons.Update(rejectedCoupon.ID, biz, models.UpdateCouponRequest{DiscountValue: 1000}, admin); !errors.Is(err, couponsvc.ErrRejected) {
		t.Fatalf("rejected coupon edited: %v", err)
	}
	if _, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "NOPE"); !errors.Is(err, payment.ErrCouponUnavailable) {
		t.Fatalf("rejected coupon quoted: %v", err)
	}
	if countAudit("reject_pricing_change") != 2 {
		t.Fatalf("reject audit entries: %d", countAudit("reject_pricing_change"))
	}

	// POST /pricing-approvals: explicit request, no change is refused.
	raw := []byte(`{"price":27000,"billing_cycle":"monthly"}`)
	if _, err = svc.Request(biz, models.CreatePricingApprovalRequest{EntityType: "add_on", EntityID: addOnID, After: raw}, sales); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("no-op request: %v", err)
	}
	if _, err = svc.Request(biz, models.CreatePricingApprovalRequest{EntityType: "add_on", EntityID: addOnID, After: []byte(`{"price":26000,"billing_cycle":"monthly","extra":1}`)}, sales); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("unknown field accepted: %v", err)
	}
	explicit, err := svc.Request(biz, models.CreatePricingApprovalRequest{EntityType: "add_on", EntityID: addOnID, After: []byte(`{"price":26000,"billing_cycle":"monthly"}`)}, sales)
	if err != nil || explicit.Status != models.ApprovalPending {
		t.Fatalf("explicit request: %+v %v", explicit, err)
	}

	// Another business never sees or decides this business's requests.
	const other = "262acc66-6817-5440-bee6-6a5fbe4a2aba"
	if _, err = db.Exec(`INSERT INTO businesses(id,name) VALUES ($1,'Other Business')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Approve(ctx, explicit.ID, other, admin); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("cross-business approve: %v", err)
	}
	asTenant := func(scope, query string) (int, error) {
		tx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec("SET LOCAL ROLE " + pq.QuoteIdentifier("paylanggan_tenant")); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(`SELECT set_config('app.business_id',$1,true)`, scope); err != nil {
			t.Fatal(err)
		}
		var n int
		err = tx.Get(&n, query)
		return n, err
	}
	if n, err := asTenant(biz, `SELECT count(*) FROM pricing_approvals`); err != nil || n != 6 {
		t.Fatalf("tenant reads own requests: %d %v", n, err)
	}
	if n, err := asTenant(other, `SELECT count(*) FROM pricing_approvals`); err != nil || n != 0 {
		t.Fatalf("tenant reads other business requests: %d %v", n, err)
	}
	if _, err := asTenant(biz, `WITH d AS (DELETE FROM pricing_approvals RETURNING 1) SELECT count(*) FROM d`); err == nil {
		t.Fatal("tenant deleted pricing requests")
	}
}

// Run with PAYMENT_INTEGRATION=1. Plans and add-ons created by sales cannot be
// used anywhere until an admin approves them; rejected ones never can.
func TestNewCatalogItemApprovalsPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz      = "b4e3c702-c7fa-595f-a950-3a764254372b"
		product  = "00000000-0000-4000-8000-000000000001"
		basePlan = "00000000-0000-4000-8000-000000000001"
		customer = "00000000-0000-4000-8000-000000000001"
		admin    = "00000000-0000-4000-8000-000000000101"
		sales    = "00000000-0000-4000-8000-000000000102"
	)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@pricing.invalid','unused','admin'),($2,$3,'Sales','sales@pricing.invalid','unused','sales')`, []any{admin, sales, biz}},
		{`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, []any{biz}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	planRepo, addOnRepo := catalogrepo.NewPlanRepository(db), catalogrepo.NewAddOnRepository(db)
	productRepo, serviceRepo, couponRepo := catalogrepo.NewProductRepository(db), catalogrepo.NewServiceRepository(db), couponrepo.NewCouponRepository(db)
	plans := catalogsvc.NewPlanService(planRepo, productRepo)
	addOns := catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo)
	svc := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(db), planRepo, addOnRepo, couponRepo, plans, addOns, couponsvc.NewCouponService(couponRepo))
	preview := subscriptionsvc.NewSubscriptionPricingService(db, planRepo, addOnRepo, couponRepo)
	subs := subscriptionsvc.NewSubscriptionService(db, subscriptionrepo.NewSubscriptionRepository(db), subscriptionrepo.NewSubscriptionAddOnRepository(db),
		subscriptionrepo.NewSubscriptionCouponRepository(db), auditrepo.NewAuditLogRepository(db), planRepo, productRepo,
		serviceRepo, addOnRepo, couponRepo, customerrepo.NewCustomerRepository(db), billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	gateway, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), gateway, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	site, err := merchant.CreateEmbedSite(ctx, biz, payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	publicID := func(id string) string {
		var v string
		if err := db.Get(&v, `SELECT public_id FROM plans WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		return v
	}
	order := func(ref, planID string, options []payment.CheckoutAddOn) error {
		req := payment.MerchantOrderRequest{ExternalOrderID: ref, PlanID: planID, AddOns: options}
		req.Customer.Name, req.Customer.Email, req.Customer.Mobile = "Buyer", ref+"@pricing.invalid", "+628123456789"
		_, err := merchant.CreateOrder(ctx, biz, req)
		return err
	}
	// unusable checks every place a plan can be sold.
	unusable := func(stage, planID string) {
		t.Helper()
		if _, err := preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: planID}); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("%s: subscription preview: %v", stage, err)
		}
		if _, err := subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: customer, PlanID: planID}); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("%s: subscription create: %v", stage, err)
		}
		if _, err := merchant.PreviewEmbedPlan(ctx, site.PublicID, publicID(planID)); !errors.Is(err, utils.ErrNotFound) {
			t.Fatalf("%s: embed preview: %v", stage, err)
		}
		if _, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicID(planID), nil, ""); !errors.Is(err, utils.ErrNotFound) {
			t.Fatalf("%s: embed quote: %v", stage, err)
		}
		if err := order(strings.ReplaceAll(stage, " ", "-"), planID, nil); !errors.Is(err, utils.ErrNotFound) {
			t.Fatalf("%s: checkout order: %v", stage, err)
		}
	}

	// A plan created by sales is pending, with a request naming it.
	plan, approval, err := svc.CreatePlan(biz, models.CreatePlanRequest{ProductID: product, Name: "Sales Plan", Price: 90000, BillingCycle: "monthly"}, sales)
	if err != nil || plan.ApprovalStatus != models.ApprovalPending || approval == nil || approval.EntityID == nil || *approval.EntityID != plan.ID || approval.Change.Kind != models.PricingChangeCreate {
		t.Fatalf("sales plan: %+v %+v %v", plan, approval, err)
	}
	unusable("pending plan", plan.ID)
	// Editing it while pending keeps the request in step.
	if _, none, err := svc.UpdatePlan(plan.ID, biz, models.UpdatePlanRequest{Name: "Sales Plan", Price: 95000, BillingCycle: "monthly"}, sales); err != nil || none != nil {
		t.Fatalf("edit pending plan: %+v %v", none, err)
	}
	if list, _, err := svc.List(biz, models.ApprovalPending, 1, 20); err != nil || len(list) != 1 || list[0].EntityName == nil || *list[0].EntityName != "Sales Plan" {
		t.Fatalf("pending list: %+v %v", list, err)
	} else {
		var after models.PlanPricing
		if err = json.Unmarshal(list[0].Change.After, &after); err != nil || after.Price != 95000 {
			t.Fatalf("plan request not refreshed: %s %v", list[0].Change.After, err)
		}
	}
	if _, err = svc.Approve(ctx, approval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if p, _ := plans.GetByID(plan.ID, biz); p.ApprovalStatus != models.ApprovalApproved || p.Price != 95000 {
		t.Fatalf("approved plan: %+v", p)
	}
	if q, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicID(plan.ID), nil, ""); err != nil || q.Amount != 95000 {
		t.Fatalf("approved plan quote: %+v %v", q, err)
	}
	if _, err = preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: plan.ID}); err != nil {
		t.Fatalf("approved plan preview: %v", err)
	}
	if _, err = subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: customer, PlanID: plan.ID}); err != nil {
		t.Fatalf("approved plan subscription: %v", err)
	}
	if err = order("approved-plan", plan.ID, nil); err != nil {
		t.Fatalf("approved plan order: %v", err)
	}

	// A rejected new plan stays unusable; it cannot be edited, only deleted.
	rejected, rejectedApproval, err := svc.CreatePlan(biz, models.CreatePlanRequest{ProductID: product, Name: "Nope Plan", Price: 10000, BillingCycle: "monthly"}, sales)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Reject(ctx, rejectedApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if p, _ := plans.GetByID(rejected.ID, biz); p.ApprovalStatus != models.ApprovalRejected {
		t.Fatalf("rejected plan status: %+v", p)
	}
	unusable("rejected plan", rejected.ID)
	if _, err = plans.Update(rejected.ID, biz, models.UpdatePlanRequest{Price: 20000}, admin); !errors.Is(err, catalogsvc.ErrRejected) {
		t.Fatalf("rejected plan edited by admin: %v", err)
	}
	if _, _, err = svc.UpdatePlan(rejected.ID, biz, models.UpdatePlanRequest{Price: 20000}, sales); !errors.Is(err, catalogsvc.ErrRejected) {
		t.Fatalf("rejected plan edited by sales: %v", err)
	}
	if _, err = svc.Request(biz, models.CreatePricingApprovalRequest{EntityType: "plan", EntityID: rejected.ID, After: []byte(`{"price":20000,"billing_cycle":"monthly","trial_days":0}`)}, sales); err == nil {
		t.Fatal("pricing request filed for a rejected plan")
	}
	if err = plans.Delete(rejected.ID, biz, admin); err != nil {
		t.Fatalf("delete rejected plan: %v", err)
	}

	// An admin's new plan is usable at once and files no request.
	adminPlan, err := plans.Create(biz, models.CreatePlanRequest{ProductID: product, Name: "Admin Plan", Price: 70000, BillingCycle: "monthly"}, admin)
	if err != nil || adminPlan.ApprovalStatus != models.ApprovalApproved {
		t.Fatalf("admin plan: %+v %v", adminPlan, err)
	}
	if _, err = merchant.PreviewEmbedPlan(ctx, site.PublicID, publicID(adminPlan.ID)); err != nil {
		t.Fatalf("admin plan preview: %v", err)
	}

	// An add-on created by sales is not offered or accepted anywhere while pending.
	visible := true
	addOn, addOnApproval, err := svc.CreateAddOn(biz, models.CreateAddOnRequest{ProductID: product, Attachment: models.AttachmentOptional, VisibleInCheckout: &visible, Name: "Sales Extra", Price: 15000, BillingCycle: "monthly"}, sales)
	if err != nil || addOn.ApprovalStatus != models.ApprovalPending || addOnApproval == nil || *addOnApproval.EntityID != addOn.ID {
		t.Fatalf("sales add-on: %+v %+v %v", addOn, addOnApproval, err)
	}
	options := []payment.CheckoutAddOn{{AddOnID: addOn.ID, Quantity: 1}}
	offered := func(stage string, want bool) {
		t.Helper()
		p, err := merchant.PreviewEmbedPlan(ctx, site.PublicID, publicID(basePlan))
		if err != nil {
			t.Fatalf("%s: embed preview: %v", stage, err)
		}
		found := false
		for _, a := range p.AddOns {
			found = found || a.ID == addOn.ID
		}
		if found != want {
			t.Fatalf("%s: add-on offered in embed = %v", stage, found)
		}
	}
	offered("pending add-on", false)
	if _, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, publicID(basePlan), options, ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("pending add-on quoted: %v", err)
	}
	if err = order("pending-addon", basePlan, options); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("pending add-on ordered: %v", err)
	}
	withAddOn := models.CreateSubscriptionRequest{CustomerID: customer, PlanID: basePlan, AddOns: []models.CreateSubAddOnItem{{AddOnID: addOn.ID, Quantity: 1}}}
	if _, err = preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: basePlan, AddOns: withAddOn.AddOns}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("pending add-on in subscription preview: %v", err)
	}
	if _, err = subs.Create(biz, admin, withAddOn); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("pending add-on in subscription: %v", err)
	}
	if _, err = svc.Approve(ctx, addOnApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	offered("approved add-on", true)
	if q, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicID(basePlan), options, ""); err != nil || q.Amount != 165000 {
		t.Fatalf("approved add-on quote: %+v %v", q, err)
	}
	if _, err = subs.Create(biz, admin, withAddOn); err != nil {
		t.Fatalf("approved add-on subscription: %v", err)
	}

	// A rejected add-on stays out of every offer.
	nope, nopeApproval, err := svc.CreateAddOn(biz, models.CreateAddOnRequest{ProductID: product, Attachment: models.AttachmentOptional, VisibleInCheckout: &visible, Name: "Nope Extra", Price: 1000, BillingCycle: "monthly"}, sales)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Reject(ctx, nopeApproval.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if _, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, publicID(basePlan), []payment.CheckoutAddOn{{AddOnID: nope.ID, Quantity: 1}}, ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("rejected add-on quoted: %v", err)
	}
	if _, err = addOns.Update(nope.ID, biz, models.UpdateAddOnRequest{Price: 2000}, admin); !errors.Is(err, catalogsvc.ErrRejected) {
		t.Fatalf("rejected add-on edited: %v", err)
	}
	if err = addOns.Delete(nope.ID, biz, admin); err != nil {
		t.Fatalf("delete rejected add-on: %v", err)
	}
}
