package payment_test

import (
	"context"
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
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	auditsvc "pay-langgan/internal/services/audit"
	billingsvc "pay-langgan/internal/services/billing"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	customersvc "pay-langgan/internal/services/customer"
	paymentsvc "pay-langgan/internal/services/payment"
	subscriptionsvc "pay-langgan/internal/services/subscription"
)

const (
	auditBiz      = "b4e3c702-c7fa-595f-a950-3a764254372b"
	auditOtherBiz = "262acc66-6817-5440-bee6-6a5fbe4a2aba"
	auditAdmin    = "00000000-0000-4000-8000-00000000a001"
	auditSales    = "00000000-0000-4000-8000-00000000a002"
	auditOutsider = "00000000-0000-4000-8000-00000000a009"
)

// Run with PAYMENT_INTEGRATION=1. Every audited action records its actor in
// the same transaction, and the list is filtered and isolated per business.
func TestAuditActivityPostgres(t *testing.T) {
	db := paymentTestDB(t)
	mustExec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO businesses(id,name,meta) VALUES ('` + auditOtherBiz + `','Other','{}')`)
	mustExec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
		('` + auditAdmin + `','` + auditBiz + `','Rina','rina@example.invalid','x','admin'),
		('` + auditSales + `','` + auditBiz + `','Ayu','ayu@example.invalid','x','sales'),
		('` + auditOutsider + `','` + auditOtherBiz + `','Luar','luar@example.invalid','x','admin')`)
	mustExec(`INSERT INTO audit_logs(business_id,user_id,action,entity_type) VALUES ('` + auditOtherBiz + `','` + auditOutsider + `','create_customer','customer')`)

	customers := customersvc.NewCustomerService(customerrepo.NewCustomerRepository(db))
	created, err := customers.Create(auditBiz, models.CreateCustomerRequest{Name: "Budi"}, auditSales)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = customers.Update(created.ID, auditBiz, models.UpdateCustomerRequest{Name: "Budi Santoso"}, auditSales); err != nil {
		t.Fatal(err)
	}
	if err = customers.Delete(created.ID, auditBiz, auditAdmin); err != nil {
		t.Fatal(err)
	}

	services := catalogsvc.NewServiceService(catalogrepo.NewServiceRepository(db))
	service, err := services.Create(auditBiz, models.CreateServiceRequest{Name: "Konsultasi"}, auditAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = services.Update(service.ID, auditBiz, models.UpdateServiceRequest{Name: "Konsultasi Pajak"}, auditAdmin); err != nil {
		t.Fatal(err)
	}
	plans := catalogsvc.NewPlanService(catalogrepo.NewPlanRepository(db), catalogrepo.NewProductRepository(db))
	if _, err = plans.Create(auditBiz, models.CreatePlanRequest{ProductID: "00000000-0000-4000-8000-000000000001", Name: "Basic", Price: 50000, BillingCycle: "monthly"}, auditAdmin); err != nil {
		t.Fatal(err)
	}
	coupons := couponsvc.NewCouponService(couponrepo.NewCouponRepository(db))
	coupon, err := coupons.Create(auditBiz, models.CreateCouponRequest{Code: "HEMAT10", DiscountType: "percentage", DiscountValue: 10}, auditAdmin)
	if err != nil {
		t.Fatal(err)
	}
	// A failed action leaves no audit entry: the code is already taken.
	if _, err = coupons.Create(auditBiz, models.CreateCouponRequest{Code: "HEMAT10", DiscountType: "fixed", DiscountValue: 5000}, auditAdmin); err == nil {
		t.Fatal("duplicate coupon code accepted")
	}
	if err = coupons.Delete(coupon.ID, auditBiz, auditAdmin); err != nil {
		t.Fatal(err)
	}

	invoices := billingsvc.NewInvoiceService(db, billingrepo.NewInvoiceRepository(db))
	if _, err = invoices.MarkPaid("00000000-0000-4000-8000-000000000001", auditBiz, auditSales); err != nil {
		t.Fatal(err)
	}

	auditRepo := auditrepo.NewAuditLogRepository(db)
	subs := subscriptionsvc.NewSubscriptionService(db, subscriptionrepo.NewSubscriptionRepository(db), subscriptionrepo.NewSubscriptionAddOnRepository(db),
		subscriptionrepo.NewSubscriptionCouponRepository(db), auditRepo, catalogrepo.NewPlanRepository(db), catalogrepo.NewProductRepository(db),
		catalogrepo.NewServiceRepository(db), catalogrepo.NewAddOnRepository(db), couponrepo.NewCouponRepository(db), customerrepo.NewCustomerRepository(db),
		billingrepo.NewInvoiceRepository(db))
	if _, err = subs.Pause("00000000-0000-4000-8000-000000000001", auditBiz, auditSales, "libur"); err != nil {
		t.Fatal(err)
	}

	gateways := paymentsvc.NewBusinessGatewayService(db, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", "https://api.example.invalid")
	gateways.SetCredentialVerifier(func(context.Context, paymentsvc.BusinessGatewayInput) paymentsvc.CredentialCheck {
		return paymentsvc.CredentialsUnchecked
	})
	if _, err = gateways.Save(t.Context(), auditBiz, paymentsvc.BusinessGatewayInput{Provider: "xendit", Environment: "sandbox", XenditSecretKey: "xnd_secret_value", XenditCallbackToken: "callback-value"}, auditAdmin); err != nil {
		t.Fatal(err)
	}
	if err = gateways.Delete(t.Context(), auditBiz, auditAdmin); err != nil {
		t.Fatal(err)
	}

	svc := auditsvc.NewService(auditRepo)
	all, total, _, err := svc.List(auditBiz, auditsvc.Query{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for i := len(all) - 1; i >= 0; i-- {
		actions = append(actions, all[i].Action)
	}
	want := "create_customer,update_customer,delete_customer,create_service,update_service,create_plan,create_coupon,delete_coupon,mark_invoice_paid,pause_subscription,update_payment_gateway,delete_payment_gateway"
	if strings.Join(actions, ",") != want || total != 12 {
		t.Fatalf("audit actions (oldest first) = %v (total %d)", actions, total)
	}
	byAction := map[string]models.AuditLogEntry{}
	for _, entry := range all {
		byAction[entry.Action] = entry
	}
	if e := byAction["update_customer"]; e.Actor == nil || e.Actor.Name != "Ayu" || e.Actor.Role != "sales" || e.OldValue["name"] != "Budi" || e.NewValue["name"] != "Budi Santoso" {
		t.Fatalf("update_customer entry: %+v actor %+v", e, e.Actor)
	}
	if e := byAction["mark_invoice_paid"]; e.NewValue["number"] != "INV-TEST" || e.Actor == nil || e.Actor.ID != auditSales {
		t.Fatalf("mark_invoice_paid entry: %+v", e)
	}
	if e := byAction["pause_subscription"]; e.NewValue["customer"] != "Alya" || e.NewValue["plan"] != "Pro" {
		t.Fatalf("pause_subscription label: %+v", e.NewValue)
	}
	gatewayEntry := byAction["update_payment_gateway"]
	if gatewayEntry.NewValue["provider"] != "xendit" || strings.Contains(fmt.Sprint(gatewayEntry.NewValue, gatewayEntry.OldValue), "secret") {
		t.Fatalf("gateway entry: %+v", gatewayEntry.NewValue)
	}

	// Filters and pagination.
	mine, total, _, err := svc.List(auditBiz, auditsvc.Query{UserID: auditSales, Limit: 2, Page: 1})
	if err != nil || total != 4 || len(mine) != 2 || mine[0].Action != "pause_subscription" {
		t.Fatalf("user filter: %d %v %v", total, mine, err)
	}
	filtered, total, _, err := svc.List(auditBiz, auditsvc.Query{Actions: "create_coupon,delete_coupon", Limit: 10})
	if err != nil || total != 2 || len(filtered) != 2 {
		t.Fatalf("action filter: %d %v", total, err)
	}
	if _, _, _, err = svc.List(auditBiz, auditsvc.Query{Actions: "drop_table"}); err == nil {
		t.Fatal("unknown action accepted")
	}
	if _, _, _, err = svc.List(auditBiz, auditsvc.Query{UserID: "1 OR 1=1"}); err == nil {
		t.Fatal("invalid user id accepted")
	}
	none, total, _, err := svc.List(auditBiz, auditsvc.Query{From: "2001-01-01", To: "2001-01-31"})
	if err != nil || total != 0 || len(none) != 0 {
		t.Fatalf("date filter returned %d", total)
	}
	mustExec(`UPDATE audit_logs SET created_at='2026-01-15 23:30:00+08' WHERE action='create_service'`)
	day, total, _, err := svc.List(auditBiz, auditsvc.Query{From: "2026-01-15", To: "2026-01-15"})
	if err != nil || total != 1 || day[0].Action != "create_service" {
		t.Fatalf("one-day filter in business time zone: %d %v", total, err)
	}

	// Asking for another business's member returns nothing.
	if leaked, total, _, err := svc.List(auditBiz, auditsvc.Query{UserID: auditOutsider}); err != nil || total != 0 || len(leaked) != 0 {
		t.Fatalf("other business's member leaked: %d", total)
	}

	// Through the tenant role with RLS, a pool scoped to this business cannot
	// read or write the other business's entries even when asking directly.
	var schema string
	if err = db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_tenant -c app.business_id=%s'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, auditBiz)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := auditsvc.NewService(auditrepo.NewAuditLogRepository(&database.DB{DB: pool}))
	own, total, _, err := tenant.List(auditBiz, auditsvc.Query{Limit: 100})
	if err != nil || total != 12 || len(own) != 12 {
		t.Fatalf("tenant pool saw %d own entries: %v", total, err)
	}
	other, total, _, err := tenant.List(auditOtherBiz, auditsvc.Query{Limit: 100})
	if err != nil || total != 0 || len(other) != 0 {
		t.Fatalf("tenant pool saw %d entries of another business: %v", total, err)
	}
	if _, err = pool.Exec(`INSERT INTO audit_logs(business_id,action,entity_type) VALUES ($1,'create_customer','customer')`, auditOtherBiz); err == nil {
		t.Fatal("tenant pool wrote an entry for another business")
	}
	if _, err = pool.Exec(`INSERT INTO audit_logs(business_id,user_id,action,entity_type) VALUES ($1,$2,'create_customer','customer')`, auditBiz, auditOutsider); err == nil {
		t.Fatal("tenant pool recorded another business's member as actor")
	}
}
