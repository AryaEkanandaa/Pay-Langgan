package payment_test

import (
	"context"
	"errors"
	"math"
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

// Run with PAYMENT_INTEGRATION=1. Phase 4.2: percentage discounts round to
// whole rupiah the same way in the preview, the invoice and the embed quote;
// prices and discounts follow the whole-rupiah rules, except values kept from
// before them; migration 70 refuses negative amounts.
func TestAmountRulesPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz      = "b4e3c702-c7fa-595f-a950-3a764254372b"
		product  = "00000000-0000-4000-8000-000000000001"
		customer = "00000000-0000-4000-8000-000000000001"
		admin    = "00000000-0000-4000-8000-000000000101"
		sales    = "00000000-0000-4000-8000-000000000102"
	)
	if _, err := db.Exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@amounts.invalid','unused','admin'),($2,$3,'Sales','sales@amounts.invalid','unused','sales')`, admin, sales, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, biz); err != nil {
		t.Fatal(err)
	}
	planRepo, addOnRepo := catalogrepo.NewPlanRepository(db), catalogrepo.NewAddOnRepository(db)
	productRepo, serviceRepo, couponRepo := catalogrepo.NewProductRepository(db), catalogrepo.NewServiceRepository(db), couponrepo.NewCouponRepository(db)
	plans := catalogsvc.NewPlanService(planRepo, productRepo)
	addOns := catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo)
	coupons := couponsvc.NewCouponService(couponRepo)
	approvals := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(db), planRepo, addOnRepo, couponRepo, plans, addOns, coupons)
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

	// 15% of Rp99.999 is Rp14.999,85: every path charges Rp84.999.
	plan, err := plans.Create(biz, models.CreatePlanRequest{ProductID: product, Name: "Odd", Price: 99999, BillingCycle: "monthly"}, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = coupons.Create(biz, models.CreateCouponRequest{Code: "LIMABELAS", DiscountType: "percentage", DiscountValue: 15}, admin); err != nil {
		t.Fatal(err)
	}
	quote, err := preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: plan.ID, CouponCode: "LIMABELAS"})
	if err != nil || quote.TotalAmount != 84999 || quote.DiscountAmount != 15000 || quote.PlanAmount != 99999 || len(quote.Items) != 2 || quote.Items[1].Subtotal != -15000 {
		t.Fatalf("preview: %+v %v", quote, err)
	}
	sub, err := subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: customer, PlanID: plan.ID, CouponCode: "LIMABELAS"})
	if err != nil {
		t.Fatal(err)
	}
	var invoiceAmount float64
	if err = db.Get(&invoiceAmount, `SELECT amount FROM invoices WHERE subscription_id=$1`, sub.ID); err != nil {
		t.Fatal(err)
	}
	if invoiceAmount != quote.TotalAmount || invoiceAmount != math.Trunc(invoiceAmount) {
		t.Fatalf("invoice %v differs from preview %v", invoiceAmount, quote.TotalAmount)
	}
	var publicPlan string
	if err = db.Get(&publicPlan, `SELECT public_id FROM plans WHERE id=$1`, plan.ID); err != nil {
		t.Fatal(err)
	}
	if embed, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "LIMABELAS"); err != nil || embed.Amount != 84999 {
		t.Fatalf("embed quote: %+v %v", embed, err)
	}

	// New prices and discounts must be whole rupiah within the invoice limit.
	for _, price := range []float64{1000.5, 0.5, -1000, utils.MaxRupiah + 1} {
		if _, err = plans.Create(biz, models.CreatePlanRequest{ProductID: product, Name: "Bad", Price: price, BillingCycle: "monthly"}, admin); !errors.Is(err, utils.ErrPrice) {
			t.Fatalf("plan price %v: %v", price, err)
		}
		if _, err = addOns.Create(biz, models.CreateAddOnRequest{ProductID: product, Name: "Bad", Price: price, BillingCycle: "monthly"}, admin); !errors.Is(err, utils.ErrPrice) {
			t.Fatalf("add-on price %v: %v", price, err)
		}
	}
	for _, bad := range []models.CreateCouponRequest{
		{Code: "PECAHAN", DiscountType: "fixed", DiscountValue: 2500.5},
		{Code: "BESAR", DiscountType: "fixed", DiscountValue: utils.MaxRupiah + 1},
		{Code: "LEBIH", DiscountType: "percentage", DiscountValue: 100.5},
		{Code: "TIGADESIMAL", DiscountType: "percentage", DiscountValue: 12.345},
	} {
		if _, err = coupons.Create(biz, bad, admin); !errors.Is(err, utils.ErrDiscount) {
			t.Fatalf("coupon %+v: %v", bad, err)
		}
	}
	if _, _, err = approvals.UpdatePlan(plan.ID, biz, models.UpdatePlanRequest{Price: 1000.5}, sales); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("sales request with cents: %v", err)
	}

	// Values saved before the rules stay editable as long as they are kept.
	const legacyPlan = "00000000-0000-4000-8000-000000000031"
	const legacyCoupon = "00000000-0000-4000-8000-000000000032"
	if _, err = db.Exec(`INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES($1,$2,'Lama',1000.50,'monthly')`, legacyPlan, product); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO coupons(id,business_id,code,discount_type,discount_value) VALUES($1,$2,'LAMA','fixed',2500.50)`, legacyCoupon, biz); err != nil {
		t.Fatal(err)
	}
	trial := 7
	if p, err := plans.Update(legacyPlan, biz, models.UpdatePlanRequest{Name: "Lama Baru", Price: 1000.5, TrialDays: &trial}, admin); err != nil || p.Price != 1000.5 || p.Name != "Lama Baru" {
		t.Fatalf("rename legacy plan: %+v %v", p, err)
	}
	if _, err = plans.Update(legacyPlan, biz, models.UpdatePlanRequest{Price: 1000.75}, admin); !errors.Is(err, utils.ErrPrice) {
		t.Fatalf("new price with cents: %v", err)
	}
	if p, err := plans.Update(legacyPlan, biz, models.UpdatePlanRequest{Price: 1000}, admin); err != nil || p.Price != 1000 {
		t.Fatalf("fix legacy price: %+v %v", p, err)
	}
	if _, err = db.Exec(`UPDATE plans SET price=1000.50 WHERE id=$1`, legacyPlan); err != nil {
		t.Fatal(err)
	}
	if _, approval, err := approvals.UpdatePlan(legacyPlan, biz, models.UpdatePlanRequest{TrialDays: &trial, BillingCycle: "yearly"}, sales); err != nil || approval == nil {
		t.Fatalf("sales change to legacy plan keeping its price: %+v %v", approval, err)
	}
	if c, err := coupons.Update(legacyCoupon, biz, models.UpdateCouponRequest{Code: "LAMA2"}, admin); err != nil || c.Code != "LAMA2" || c.DiscountValue != 2500.5 {
		t.Fatalf("rename legacy coupon: %+v %v", c, err)
	}
	if _, err = coupons.Update(legacyCoupon, biz, models.UpdateCouponRequest{DiscountValue: 2600.5}, admin); !errors.Is(err, utils.ErrDiscount) {
		t.Fatalf("new discount with cents: %v", err)
	}

	// Migration 70: the database refuses negative amounts and prices.
	for _, stmt := range []string{
		`UPDATE plans SET price=-1 WHERE id='` + legacyPlan + `'`,
		`INSERT INTO add_ons(service_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000001','Minus',-1,'monthly')`,
		`INSERT INTO payments(invoice_id,provider,amount,status) VALUES('00000000-0000-4000-8000-000000000001','xendit',-1,'pending')`,
		`UPDATE invoices SET amount=-1 WHERE id='00000000-0000-4000-8000-000000000001'`,
	} {
		var pqErr *pq.Error
		if _, err = db.Exec(stmt); !errors.As(err, &pqErr) || pqErr.Code != "23514" {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}
