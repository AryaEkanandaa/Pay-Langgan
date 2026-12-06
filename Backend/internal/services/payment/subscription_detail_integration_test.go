package payment_test

import (
	"encoding/json"
	"testing"

	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	subscriptionsvc "pay-langgan/internal/services/subscription"
)

// Run with PAYMENT_INTEGRATION=1. Phase 6.3: the subscription detail reads
// its add-ons and coupons with one query each and keeps the same response;
// a failed lookup is returned instead of leaving fields empty.
func TestSubscriptionDetailPostgres(t *testing.T) {
	db := paymentTestDB(t)
	const (
		biz   = "b4e3c702-c7fa-595f-a950-3a764254372b"
		other = "00000000-0000-4000-8000-0000000000b2"
		sub   = "00000000-0000-4000-8000-000000000001"
		bare  = "00000000-0000-4000-8000-000000000002"
	)
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('` + other + `','Other');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES ('` + bare + `','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','active',NOW());
 INSERT INTO add_ons(id,service_id,name,price,billing_cycle) VALUES
  ('00000000-0000-4000-8000-0000000000a1','00000000-0000-4000-8000-000000000001','Seat',25000,'monthly'),
  ('00000000-0000-4000-8000-0000000000a2','00000000-0000-4000-8000-000000000001','Storage',10000,'monthly');
 INSERT INTO subscription_add_ons(id,subscription_id,add_on_id,quantity,created_at) VALUES
  ('00000000-0000-4000-8000-0000000000d1','` + sub + `','00000000-0000-4000-8000-0000000000a1',3,'2026-01-01 00:00:01'),
  ('00000000-0000-4000-8000-0000000000d2','` + sub + `','00000000-0000-4000-8000-0000000000a2',1,'2026-01-01 00:00:02');
 INSERT INTO coupons(id,business_id,code,discount_type,discount_value,duration,duration_cycles,deleted_at) VALUES
  ('00000000-0000-4000-8000-0000000000c1','` + biz + `','LIVE10','percentage',10,'forever',NULL,NULL),
  ('00000000-0000-4000-8000-0000000000c2','` + biz + `','GONE5','fixed',5000,'repeating',3,NOW()),
  ('00000000-0000-4000-8000-0000000000c3','` + other + `','ELSEWHERE','fixed',1000,'once',NULL,NULL);
 INSERT INTO subscription_coupons(id,subscription_id,coupon_id,duration,duration_cycles,remaining_cycles,created_at) VALUES
  ('00000000-0000-4000-8000-0000000000e1','` + sub + `','00000000-0000-4000-8000-0000000000c1','forever',NULL,NULL,'2026-01-01 00:00:01'),
  ('00000000-0000-4000-8000-0000000000e2','` + sub + `','00000000-0000-4000-8000-0000000000c2','repeating',3,2,'2026-01-01 00:00:02'),
  ('00000000-0000-4000-8000-0000000000e3','` + sub + `','00000000-0000-4000-8000-0000000000c3','once',NULL,1,'2026-01-01 00:00:03');`); err != nil {
		t.Fatal(err)
	}
	subs := subscriptionsvc.NewSubscriptionService(db, subscriptionrepo.NewSubscriptionRepository(db), subscriptionrepo.NewSubscriptionAddOnRepository(db),
		subscriptionrepo.NewSubscriptionCouponRepository(db), auditrepo.NewAuditLogRepository(db), catalogrepo.NewPlanRepository(db), catalogrepo.NewProductRepository(db),
		catalogrepo.NewServiceRepository(db), catalogrepo.NewAddOnRepository(db), couponrepo.NewCouponRepository(db), customerrepo.NewCustomerRepository(db), billingrepo.NewInvoiceRepository(db))

	detail, err := subs.GetDetail(sub, biz)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Product == nil || detail.Product.Name != "Product" || detail.Service == nil || detail.Service.Name != "Service" {
		t.Fatalf("product/service = %+v %+v", detail.Product, detail.Service)
	}
	got, err := json.Marshal(struct {
		AddOns  any `json:"add_ons"`
		Coupons any `json:"coupons"`
	}{detail.AddOns, detail.Coupons})
	if err != nil {
		t.Fatal(err)
	}
	// Same fields and order as before. The deleted coupon still shows its
	// code; a coupon of another business keeps its link but no details.
	want := `{"add_ons":[` +
		`{"id":"00000000-0000-4000-8000-0000000000d1","add_on_id":"00000000-0000-4000-8000-0000000000a1","name":"Seat","price":25000,"quantity":3},` +
		`{"id":"00000000-0000-4000-8000-0000000000d2","add_on_id":"00000000-0000-4000-8000-0000000000a2","name":"Storage","price":10000,"quantity":1}],` +
		`"coupons":[` +
		`{"id":"00000000-0000-4000-8000-0000000000e1","coupon_id":"00000000-0000-4000-8000-0000000000c1","code":"LIVE10","discount_type":"percentage","discount_value":10,"duration":"forever","duration_cycles":null,"remaining_cycles":null},` +
		`{"id":"00000000-0000-4000-8000-0000000000e2","coupon_id":"00000000-0000-4000-8000-0000000000c2","code":"GONE5","discount_type":"fixed","discount_value":5000,"duration":"repeating","duration_cycles":3,"remaining_cycles":2},` +
		`{"id":"00000000-0000-4000-8000-0000000000e3","coupon_id":"00000000-0000-4000-8000-0000000000c3","code":"","discount_type":"","discount_value":0,"duration":"once","duration_cycles":null,"remaining_cycles":1}]}`
	if string(got) != want {
		t.Fatalf("add-ons/coupons\n got %s\nwant %s", got, want)
	}

	// Without add-ons or coupons both lists stay out of the JSON, as before.
	plain, err := subs.GetDetail(bare, biz)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["add_ons"]; ok {
		t.Fatalf("add_ons present for a subscription without add-ons: %s", raw)
	}
	if _, ok := fields["coupons"]; ok {
		t.Fatalf("coupons present for a subscription without coupons: %s", raw)
	}

	// A lookup that fails is an error, not a response with empty fields.
	// Renaming the table inside this test's schema makes the query fail.
	for _, table := range []string{"add_ons", "coupons", "services", "products"} {
		if _, err := db.Exec(`ALTER TABLE ` + table + ` RENAME TO ` + table + `_hidden`); err != nil {
			t.Fatal(err)
		}
		_, err := subs.GetDetail(sub, biz)
		if _, renameErr := db.Exec(`ALTER TABLE ` + table + `_hidden RENAME TO ` + table); renameErr != nil {
			t.Fatal(renameErr)
		}
		if err == nil {
			t.Fatalf("GetDetail succeeded while %s could not be read", table)
		}
	}
	if _, err := subs.GetDetail(sub, biz); err != nil {
		t.Fatal("after restoring the tables:", err)
	}
}
