package payment_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	paymentrepo "pay-langgan/internal/repositories/payment"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	billingsvc "pay-langgan/internal/services/billing"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	payment "pay-langgan/internal/services/payment"
	pricingsvc "pay-langgan/internal/services/pricing"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. T-B: a coupon discounts the first invoice
// (once), N invoices (repeating) or every invoice (forever); the count left
// lives on the subscription and is taken when an invoice is issued, once per
// period; deleting a coupon leaves running subscriptions alone; sales needs
// an admin to change a duration.
func TestCouponDurationPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz   = "b4e3c702-c7fa-595f-a950-3a764254372b"
		plan  = "00000000-0000-4000-8000-000000000001" // Pro, 150.000 monthly
		admin = "00000000-0000-4000-8000-000000000101"
		sales = "00000000-0000-4000-8000-000000000102"
	)
	if _, err := db.Exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
 ($1,$3,'Admin','admin@duration.invalid','unused','admin'),($2,$3,'Sales','sales@duration.invalid','unused','sales')`, admin, sales, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES($1,'active',NOW()+INTERVAL '1 month')`, biz); err != nil {
		t.Fatal(err)
	}
	planRepo, addOnRepo := catalogrepo.NewPlanRepository(db), catalogrepo.NewAddOnRepository(db)
	productRepo, serviceRepo, couponRepo := catalogrepo.NewProductRepository(db), catalogrepo.NewServiceRepository(db), couponrepo.NewCouponRepository(db)
	coupons := couponsvc.NewCouponService(couponRepo)
	approvals := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(db), planRepo, addOnRepo, couponRepo,
		catalogsvc.NewPlanService(planRepo, productRepo), catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo), coupons)
	subs := subscriptionsvc.NewSubscriptionService(db, subscriptionrepo.NewSubscriptionRepository(db), subscriptionrepo.NewSubscriptionAddOnRepository(db),
		subscriptionrepo.NewSubscriptionCouponRepository(db), auditrepo.NewAuditLogRepository(db), planRepo, productRepo,
		serviceRepo, addOnRepo, couponRepo, customerrepo.NewCustomerRepository(db), billingrepo.NewInvoiceRepository(db))
	preview := subscriptionsvc.NewSubscriptionPricingService(db, planRepo, addOnRepo, couponRepo)
	invoices := billingrepo.NewInvoiceRepository(db)
	ctx := context.Background()

	three := 3
	create := func(req models.CreateCouponRequest) *models.Coupon {
		t.Helper()
		c, err := coupons.Create(biz, req, admin)
		if err != nil {
			t.Fatal("create coupon", req.Code, err)
		}
		return c
	}
	once := create(models.CreateCouponRequest{Code: "ONCE10", DiscountType: "percentage", DiscountValue: 10})
	if once.Duration != models.CouponOnce {
		t.Fatalf("new coupon default duration = %q, want once", once.Duration)
	}
	create(models.CreateCouponRequest{Code: "REP3", DiscountType: "fixed", DiscountValue: 10000, Duration: models.CouponRepeating, DurationCycles: &three})
	forever := create(models.CreateCouponRequest{Code: "ALWAYS20", DiscountType: "percentage", DiscountValue: 20, Duration: models.CouponForever})
	for _, bad := range []models.CreateCouponRequest{
		{Code: "BAD1", DiscountType: "percentage", DiscountValue: 5, Duration: models.CouponRepeating},
		{Code: "BAD2", DiscountType: "percentage", DiscountValue: 5, Duration: models.CouponOnce, DurationCycles: &three},
		{Code: "BAD3", DiscountType: "percentage", DiscountValue: 5, Duration: "weekly"},
	} {
		if _, err := coupons.Create(biz, bad, admin); err == nil {
			t.Fatal("invalid duration accepted:", bad.Code)
		}
	}

	// Previews say how long the discount lasts.
	p, err := preview.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: plan, CouponCode: "REP3"})
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Items[len(p.Items)-1]; d.Type != "discount" || d.DiscountDuration != models.CouponRepeating || d.DiscountCycles == nil || *d.DiscountCycles != 3 {
		t.Fatalf("dashboard preview duration: %+v", d)
	}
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
	quote, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, publicPlan, nil, "ONCE10")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range quote.Items {
		found = found || item.Type == "discount" && item.DiscountDuration == models.CouponOnce
	}
	if !found {
		t.Fatalf("embed preview has no duration: %+v", quote.Items)
	}

	// One subscription per coupon; Create issues the first invoice.
	subscribe := func(n int, code string) string {
		t.Helper()
		customer := fmt.Sprintf("00000000-0000-4000-8000-0000000002%02d", n)
		if _, err := db.Exec(`INSERT INTO customers(id,business_id,name,email) VALUES($1,$2,$3,$4)`, customer, biz, code, strings.ToLower(code)+"@duration.invalid"); err != nil {
			t.Fatal(err)
		}
		d, err := subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: customer, PlanID: plan, CouponCode: code})
		if err != nil {
			t.Fatal("subscribe", code, err)
		}
		return d.ID
	}
	subOnce, subRep, subForever := subscribe(1, "ONCE10"), subscribe(2, "REP3"), subscribe(3, "ALWAYS20")
	var firstStart time.Time
	if err = db.Get(&firstStart, `SELECT period_start FROM invoices WHERE subscription_id=$1`, subOnce); err != nil {
		t.Fatal(err)
	}
	// Renewals: issue the next periods directly, as the renewal job does.
	issue := func(sub string, start time.Time, initial bool) float64 {
		t.Helper()
		tx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		inv, err := billingsvc.IssueInvoice(tx, invoices, sub, start, start.AddDate(0, 1, 0), "monthly", initial)
		if err != nil {
			t.Fatal("issue", sub, start, err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return inv.Amount
	}
	amounts := func(sub string) []float64 {
		t.Helper()
		var rows []float64
		if err := db.Select(&rows, `SELECT amount FROM invoices WHERE subscription_id=$1 ORDER BY period_start`, sub); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	remaining := func(sub string) *int {
		t.Helper()
		var left *int
		if err := db.Get(&left, `SELECT remaining_cycles FROM subscription_coupons WHERE subscription_id=$1`, sub); err != nil {
			t.Fatal(err)
		}
		return left
	}
	for month := 1; month <= 4; month++ {
		start := firstStart.AddDate(0, month, 0)
		for _, sub := range []string{subOnce, subRep, subForever} {
			issue(sub, start, false)
		}
	}
	want := map[string]string{
		subOnce:    "[135000 150000 150000 150000 150000]",
		subRep:     "[140000 140000 140000 150000 150000]",
		subForever: "[120000 120000 120000 120000 120000]",
	}
	for sub, w := range want {
		if got := fmt.Sprint(amounts(sub)); got != w {
			t.Fatalf("invoices of %s = %s, want %s", sub, got, w)
		}
	}
	if left := remaining(subOnce); left == nil || *left != 0 {
		t.Fatal("once left", left)
	}
	if left := remaining(subRep); left == nil || *left != 0 {
		t.Fatal("repeating left", left)
	}
	if left := remaining(subForever); left != nil {
		t.Fatal("forever has a count", *left)
	}
	detail, err := subs.GetDetail(subRep, biz)
	if err != nil || len(detail.Coupons) != 1 || detail.Coupons[0].Duration != models.CouponRepeating || detail.Coupons[0].RemainingCycles == nil || *detail.Coupons[0].RemainingCycles != 0 {
		t.Fatalf("subscription detail coupon: %+v %v", detail, err)
	}

	// Issuing a period again (its invoice was removed) keeps the discount the
	// period already took and takes nothing more.
	if _, err = db.Exec(`DELETE FROM invoices WHERE subscription_id=$1 AND period_start=$2`, subOnce, firstStart); err != nil {
		t.Fatal(err)
	}
	if got := issue(subOnce, firstStart, true); got != 135000 {
		t.Fatal("reissued first invoice lost its discount:", got)
	}
	if left := remaining(subOnce); left == nil || *left != 0 {
		t.Fatal("reissue took another cycle:", left)
	}

	// Deleting a coupon keeps the discount of subscriptions that use it,
	// stops new use and frees the code.
	if err = coupons.Delete(forever.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	if got := issue(subForever, firstStart.AddDate(0, 5, 0), false); got != 120000 {
		t.Fatal("deleted coupon stopped discounting a running subscription:", got)
	}
	if c, _ := couponRepo.FindByCode(biz, "ALWAYS20"); c != nil {
		t.Fatal("deleted coupon still found by code")
	}
	if list, total, err := coupons.GetAll(biz, 1, 50, "ALWAYS20"); err != nil || total != 0 || len(list) != 0 {
		t.Fatal("deleted coupon still listed", total, err)
	}
	if _, err = subs.ApplyCoupon(subOnce, biz, admin, "ALWAYS20"); err == nil {
		t.Fatal("deleted coupon applied to a subscription")
	}
	if detail, err = subs.GetDetail(subForever, biz); err != nil || len(detail.Coupons) != 1 || detail.Coupons[0].Code != "ALWAYS20" {
		t.Fatalf("subscription lost its deleted coupon: %+v %v", detail, err)
	}
	create(models.CreateCouponRequest{Code: "ALWAYS20", DiscountType: "percentage", DiscountValue: 5})

	// Changing a coupon's duration affects later subscriptions only.
	cycles2 := 2
	if _, err = coupons.Update(once.ID, biz, models.UpdateCouponRequest{Duration: models.CouponRepeating, DurationCycles: &cycles2}, admin); err != nil {
		t.Fatal(err)
	}
	if left := remaining(subOnce); left == nil || *left != 0 {
		t.Fatal("coupon change reached an existing subscription:", left)
	}

	// Sales: a duration change waits for an admin.
	c, approval, err := approvals.UpdateCoupon(once.ID, biz, models.UpdateCouponRequest{Duration: models.CouponForever}, sales)
	if err != nil || approval == nil || c.Duration != models.CouponRepeating {
		t.Fatalf("sales duration change: %+v %+v %v", c, approval, err)
	}
	if _, err = approvals.Approve(ctx, approval.ID, biz, admin); err != nil {
		t.Fatal("approve duration:", err)
	}
	if c, err = coupons.GetByID(once.ID, biz); err != nil || c.Duration != models.CouponForever || c.DurationCycles != nil {
		t.Fatalf("approved duration: %+v %v", c, err)
	}
	// A cycle count only change is also a pricing change.
	if _, approval, err = approvals.UpdateCoupon(once.ID, biz, models.UpdateCouponRequest{Duration: models.CouponRepeating, DurationCycles: &three}, sales); err != nil || approval == nil {
		t.Fatalf("sales repeating change filed no request: %+v %v", approval, err)
	}
	// Deleting the coupon closes its open request.
	if err = coupons.Delete(once.ID, biz, admin); err != nil {
		t.Fatal(err)
	}
	var open int
	if err = db.Get(&open, `SELECT count(*) FROM pricing_approvals WHERE entity_id=$1 AND status='pending'`, once.ID); err != nil || open != 0 {
		t.Fatal("deleted coupon kept an open request", open, err)
	}
}

// Migration 72 on existing data: old coupons and the subscriptions using them
// become forever, so running bills keep their discount.
func TestCouponDurationMigrationPostgres(t *testing.T) {
	if os.Getenv("PAYMENT_INTEGRATION") != "1" {
		t.Skip("set PAYMENT_INTEGRATION=1 for isolated PostgreSQL tests")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("coupon_duration_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") }()
	pool, err := sqlx.Connect("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	sort.Strings(files)
	apply := func(file string) {
		t.Helper()
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	i := 0
	for ; i < len(files) && !strings.Contains(filepath.Base(files[i]), "-72_"); i++ {
		apply(files[i])
	}
	if i == len(files) {
		t.Fatal("migration 72 not found")
	}
	if _, err = pool.Exec(`INSERT INTO businesses(id,name) VALUES ('b4e3c702-c7fa-595f-a950-3a764254372b','Lama');
 INSERT INTO services(id,business_id,name) VALUES ('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','S');
 INSERT INTO products(id,service_id,name) VALUES ('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','P');
 INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES ('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Pro',150000,'monthly');
 INSERT INTO customers(id,business_id,name) VALUES ('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','A');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES ('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','active',NOW());
 INSERT INTO coupons(id,business_id,code,discount_type,discount_value) VALUES ('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','OLD','percentage',10);
 INSERT INTO subscription_coupons(subscription_id,coupon_id) VALUES ('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001');`); err != nil {
		t.Fatal(err)
	}
	for ; i < len(files); i++ {
		apply(files[i])
	}
	var row struct {
		Coupon    string `db:"coupon"`
		Link      string `db:"link"`
		Remaining *int   `db:"remaining_cycles"`
	}
	if err = pool.Get(&row, `SELECT c.duration coupon, sc.duration link, sc.remaining_cycles FROM coupons c JOIN subscription_coupons sc ON sc.coupon_id=c.id`); err != nil {
		t.Fatal(err)
	}
	if row.Coupon != models.CouponForever || row.Link != models.CouponForever || row.Remaining != nil {
		t.Fatalf("existing coupon after migration: %+v", row)
	}
	var def string
	if err = pool.Get(&def, `SELECT column_default FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='coupons' AND column_name='duration'`); err != nil || !strings.Contains(def, "once") {
		t.Fatalf("new coupon default %q %v", def, err)
	}
}
