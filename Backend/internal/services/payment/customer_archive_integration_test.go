package payment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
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
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	customersvc "pay-langgan/internal/services/customer"
	payment "pay-langgan/internal/services/payment"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. T-A: a customer with history is archived,
// never deleted; the database refuses to delete money history; an archived
// customer is hidden and gets no new subscription until restored.
func TestCustomerArchivePostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz      = "b4e3c702-c7fa-595f-a950-3a764254372b"
		active   = "00000000-0000-4000-8000-000000000001" // from paymentTestDB: active subscription
		history  = "00000000-0000-4000-8000-000000000021" // cancelled subscription, paid invoice
		empty    = "00000000-0000-4000-8000-000000000022" // no subscriptions
		returner = "00000000-0000-4000-8000-000000000023" // archived, buys again through the embed
		actor    = "00000000-0000-4000-8000-0000000000aa"
	)
	if _, err := db.Exec(`
 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('` + biz + `','active',NOW()+INTERVAL '1 month');
 INSERT INTO users(id,business_id,name,email,password,role) VALUES('` + actor + `','` + biz + `','Admin','archive-admin@example.invalid','unused','admin');
 INSERT INTO customers(id,business_id,name,email) VALUES
  ('` + history + `','` + biz + `','Riwayat','riwayat@example.com'),
  ('` + empty + `','` + biz + `','Kosong','kosong@example.com'),
  ('` + returner + `','` + biz + `','Kembali','kembali@example.com');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES
  ('00000000-0000-4000-8000-000000000021','` + history + `','00000000-0000-4000-8000-000000000001','cancelled',NOW()),
  ('00000000-0000-4000-8000-000000000023','` + returner + `','00000000-0000-4000-8000-000000000001','cancelled',NOW());
 INSERT INTO invoices(id,subscription_id,invoice_number,amount,status) VALUES
  ('00000000-0000-4000-8000-000000000021','00000000-0000-4000-8000-000000000021','INV-HIST',150000,'paid');
 INSERT INTO payments(id,invoice_id,provider,amount,status) VALUES
  ('00000000-0000-4000-8000-000000000021','00000000-0000-4000-8000-000000000021','manual',150000,'success');
 UPDATE customers SET archived_at=NOW() WHERE id='` + returner + `';`); err != nil {
		t.Fatal(err)
	}

	// The dashboard runs on the tenant pool (role paylanggan_tenant, RLS).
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
	customers := customersvc.NewCustomerService(customerrepo.NewCustomerRepository(tenant))
	planRepo, addOnRepo := catalogrepo.NewPlanRepository(tenant), catalogrepo.NewAddOnRepository(tenant)
	subs := subscriptionsvc.NewSubscriptionService(tenant, subscriptionrepo.NewSubscriptionRepository(tenant), subscriptionrepo.NewSubscriptionAddOnRepository(tenant),
		subscriptionrepo.NewSubscriptionCouponRepository(tenant), auditrepo.NewAuditLogRepository(tenant), planRepo, catalogrepo.NewProductRepository(tenant),
		catalogrepo.NewServiceRepository(tenant), addOnRepo, couponrepo.NewCouponRepository(tenant), customerrepo.NewCustomerRepository(tenant), billingrepo.NewInvoiceRepository(tenant))

	count := func(query string, args ...interface{}) (n int) {
		t.Helper()
		if err := db.Get(&n, query, args...); err != nil {
			t.Fatal(err)
		}
		return n
	}
	audits := func(action, id string) int {
		return count(`SELECT COUNT(*) FROM audit_logs WHERE action=$1 AND entity_id=$2`, action, id)
	}
	money := func() string {
		return fmt.Sprint(count(`SELECT COUNT(*) FROM subscriptions`), count(`SELECT COUNT(*) FROM invoices`), count(`SELECT COUNT(*) FROM payments`))
	}
	before := money()

	// Deleting a customer with history is refused and changes nothing.
	for _, id := range []string{history, active} {
		if err := customers.Delete(id, biz, actor); !errors.Is(err, customerrepo.ErrHasHistory) {
			t.Fatalf("delete %s with history: %v", id, err)
		}
	}
	if money() != before || count(`SELECT COUNT(*) FROM customers WHERE id IN ($1,$2)`, history, active) != 2 || audits("delete_customer", history) != 0 {
		t.Fatal("refused delete changed data")
	}

	// The database itself refuses to delete money history (RESTRICT, 23001).
	for _, q := range []string{
		`DELETE FROM customers WHERE id='` + history + `'`,
		`DELETE FROM subscriptions WHERE id='00000000-0000-4000-8000-000000000021'`,
		`DELETE FROM invoices WHERE id='00000000-0000-4000-8000-000000000021'`,
	} {
		var pqErr *pq.Error
		if _, err := db.Exec(q); !errors.As(err, &pqErr) || pqErr.Code != "23001" {
			t.Fatalf("%s: want restrict violation, got %v", q, err)
		}
	}
	if money() != before {
		t.Fatal("refused SQL delete changed data")
	}

	// A running subscription blocks archiving.
	if _, err := customers.Archive(active, biz, actor); !errors.Is(err, customerrepo.ErrHasRunningSubscriptions) {
		t.Fatal("archived a customer with an active subscription:", err)
	}

	// Archive: hidden from the list and search (the pickers use it), shown by the archive filter.
	got, err := customers.Archive(history, biz, actor)
	if err != nil || got.ArchivedAt == nil {
		t.Fatal("archive:", got, err)
	}
	if _, err = customers.Archive(history, biz, actor); err != nil || audits("archive_customer", history) != 1 {
		t.Fatalf("second archive: err=%v entries=%d", err, audits("archive_customer", history))
	}
	list := func(f customerrepo.ListFilter) map[string]bool {
		t.Helper()
		items, total, err := customers.GetAll(biz, 1, 100, f)
		if err != nil || total != len(items) {
			t.Fatal("list:", total, len(items), err)
		}
		ids := map[string]bool{}
		for _, item := range items {
			ids[item.ID] = true
		}
		return ids
	}
	if ids := list(customerrepo.ListFilter{}); ids[history] || ids[returner] || !ids[active] || !ids[empty] {
		t.Fatal("default list shows archived or hides others:", ids)
	}
	if ids := list(customerrepo.ListFilter{Search: "riwayat"}); len(ids) != 0 {
		t.Fatal("picker search found an archived customer:", ids)
	}
	if ids := list(customerrepo.ListFilter{Archived: customerrepo.ArchivedOnly}); len(ids) != 2 || !ids[history] || !ids[returner] {
		t.Fatal("archive filter:", ids)
	}
	if ids := list(customerrepo.ListFilter{Archived: customerrepo.ArchivedAll}); len(ids) != 4 {
		t.Fatal("all filter:", ids)
	}
	if _, _, err = customers.GetAll(biz, 1, 10, customerrepo.ListFilter{Archived: "yes"}); err == nil {
		t.Fatal("invalid archive filter accepted")
	}
	if money() != before {
		t.Fatal("archive changed money history")
	}

	// No new subscription for an archived customer.
	req := models.CreateSubscriptionRequest{CustomerID: history, PlanID: "00000000-0000-4000-8000-000000000001"}
	if _, err = subs.Create(biz, actor, req); !errors.Is(err, customerrepo.ErrArchived) {
		t.Fatal("subscription for archived customer:", err)
	}

	// Restore: visible again and can subscribe.
	got, err = customers.Restore(history, biz, actor)
	if err != nil || got.ArchivedAt != nil || audits("restore_customer", history) != 1 {
		t.Fatal("restore:", got, err)
	}
	if ids := list(customerrepo.ListFilter{Search: "riwayat"}); !ids[history] {
		t.Fatal("restored customer still hidden")
	}
	if _, err = subs.Create(biz, actor, req); err != nil {
		t.Fatal("subscription after restore:", err)
	}

	// An empty customer can still be deleted.
	if err = customers.Delete(empty, biz, actor); err != nil {
		t.Fatal("delete empty customer:", err)
	}
	if count(`SELECT COUNT(*) FROM customers WHERE id=$1`, empty) != 0 || audits("delete_customer", empty) != 1 {
		t.Fatal("empty customer not deleted")
	}
	if err = customers.Delete(empty, biz, actor); err == nil {
		t.Fatal("deleted a missing customer")
	}

	// An archived customer who buys again through the embed is restored, not duplicated.
	gateway, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), gateway, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	site, err := merchant.CreateEmbedSite(ctx, biz, payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var planPublic string
	if err = db.Get(&planPublic, `SELECT public_id FROM plans WHERE id='00000000-0000-4000-8000-000000000001'`); err != nil {
		t.Fatal(err)
	}
	order := payment.EmbedOrderRequest{PlanPublicID: planPublic, RequestID: "archive-return-1"}
	order.Customer.Name = "Kembali"
	order.Customer.Email = "KEMBALI@example.com"
	order.Customer.Mobile = "+628123456789"
	placed, err := merchant.CreateEmbedOrder(ctx, site.PublicID, "", order)
	if err != nil {
		t.Fatal("embed order:", err)
	}
	var owner string
	if err = db.Get(&owner, `SELECT customer_id FROM subscriptions WHERE id=$1`, placed.SubscriptionID); err != nil || owner != returner {
		t.Fatal("embed order customer:", owner, err)
	}
	if count(`SELECT COUNT(*) FROM customers WHERE lower(email)='kembali@example.com'`) != 1 ||
		count(`SELECT COUNT(*) FROM customers WHERE id=$1 AND archived_at IS NULL`, returner) != 1 ||
		count(`SELECT COUNT(*) FROM audit_logs WHERE action='restore_customer' AND entity_id=$1 AND user_id IS NULL AND new_value->>'source'='checkout'`, returner) != 1 {
		t.Fatal("embed order did not restore the archived customer once")
	}
}
