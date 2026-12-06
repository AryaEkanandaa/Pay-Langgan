package payment_test

import (
	"errors"
	"testing"

	"pay-langgan/internal/models"
	billingrepo "pay-langgan/internal/repositories/billing"
	customerrepo "pay-langgan/internal/repositories/customer"
	revenuerepo "pay-langgan/internal/repositories/revenue"
	subrepo "pay-langgan/internal/repositories/subscription"
	customer "pay-langgan/internal/services/customer"
	"pay-langgan/internal/utils"
)

func TestCustomerLifecyclePostgres(t *testing.T) {
	db := paymentTestDB(t)
	_, err := db.Exec(`INSERT INTO businesses(id,name) VALUES('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other');
 INSERT INTO customers(id,business_id,name,email) VALUES
 ('00000000-0000-4000-8000-000000000002','b4e3c702-c7fa-595f-a950-3a764254372b','Pending','pending@example.com'),('00000000-0000-4000-8000-000000000003','b4e3c702-c7fa-595f-a950-3a764254372b','Trial','trial@example.com'),
 ('00000000-0000-4000-8000-000000000004','b4e3c702-c7fa-595f-a950-3a764254372b','Cancelled','cancelled@example.com'),('00000000-0000-4000-8000-000000000005','b4e3c702-c7fa-595f-a950-3a764254372b','Lead','lead@example.com'),('00000000-0000-4000-8000-000000000006','262acc66-6817-5440-bee6-6a5fbe4a2aba','Other','other@example.com');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,trial_ends_at) VALUES
 ('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','pending',NOW(),NULL),('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000001','trial',NOW(),NOW()+INTERVAL '1 day'),('00000000-0000-4000-8000-000000000004','00000000-0000-4000-8000-000000000004','00000000-0000-4000-8000-000000000001','cancelled',NOW(),NULL);
 INSERT INTO invoices(id,subscription_id,invoice_number,amount,status) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000002','INV-PENDING',150000,'pending');
 INSERT INTO checkout_sessions(invoice_id,provider,reference_id,public_token_hash,status,expires_at)
 VALUES('00000000-0000-4000-8000-000000000002','xendit','expired-link','test-hash-1','created',(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 hour');
 `)
	if err != nil {
		t.Fatal(err)
	}
	repo := customerrepo.NewCustomerRepository(db)
	svc := customer.NewCustomerService(repo)
	for status, count := range map[string]int{"": 5, "active": 1, "trial": 1, "prospect": 2, "inactive": 1} {
		items, total, err := svc.GetAll("b4e3c702-c7fa-595f-a950-3a764254372b", 1, 10, customerrepo.ListFilter{Search: "", Status: status})
		if err != nil || total != count || len(items) != count {
			t.Fatalf("filter %q: total=%d items=%d err=%v", status, total, len(items), err)
		}
		for _, item := range items {
			if item.BusinessID != "b4e3c702-c7fa-595f-a950-3a764254372b" || status != "" && item.Status != status {
				t.Fatal("incorrect scope/status", item.ID)
			}
		}
	}
	items, total, err := svc.GetAll("b4e3c702-c7fa-595f-a950-3a764254372b", 1, 1, customerrepo.ListFilter{Search: "example.com", Status: "prospect"})
	if err != nil || total != 2 || len(items) != 1 {
		t.Fatal("filtered pagination", total, len(items), err)
	}
	if _, _, err := svc.GetAll("b4e3c702-c7fa-595f-a950-3a764254372b", 1, 10, customerrepo.ListFilter{Search: "", Status: "invalid"}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatal("invalid filter accepted", err)
	}
	invoiceRepo := billingrepo.NewInvoiceRepository(db)
	inv, err := invoiceRepo.FindByIDAndBusinessID("00000000-0000-4000-8000-000000000002", "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || inv.CheckoutStatus != "expired" || inv.Status != "pending" {
		t.Fatal("expired checkout invoice", inv, err)
	}
	subs, _, err := subrepo.NewSubscriptionRepository(db).FindAllByBusinessID("b4e3c702-c7fa-595f-a950-3a764254372b", 1, 10, "pending", "")
	if err != nil || len(subs) != 1 || subs[0].CheckoutStatus != "expired" {
		t.Fatal("expired checkout subscription", subs, err)
	}
	// A replacement link clears the expired indication; it does not activate access.
	if _, err = db.Exec(`INSERT INTO checkout_sessions(invoice_id,provider,reference_id,public_token_hash,status,expires_at)
 VALUES('00000000-0000-4000-8000-000000000002','xendit','replacement-link','test-hash-2','created',(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 hour')`); err != nil {
		t.Fatal(err)
	}
	inv, err = invoiceRepo.FindByIDAndBusinessID("00000000-0000-4000-8000-000000000002", "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || inv.CheckoutStatus != "created" {
		t.Fatal("replacement checkout", inv, err)
	}
	revenue := revenuerepo.NewDashboardRepository(db)
	if mrr, err := revenue.CalculateMRR("b4e3c702-c7fa-595f-a950-3a764254372b"); err != nil || mrr != 150000 {
		t.Fatal("pending/trial counted in MRR", mrr, err)
	}
	if active, err := revenue.CountActiveCustomers("b4e3c702-c7fa-595f-a950-3a764254372b"); err != nil || active != 2 {
		t.Fatal("pending customer counted as active", active, err)
	}
	email := " PENDING@EXAMPLE.COM "
	if _, err := svc.Create("b4e3c702-c7fa-595f-a950-3a764254372b", models.CreateCustomerRequest{Name: "Duplicate", Email: &email}, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("duplicate customer accepted", err)
	}
	if _, err := svc.Update("00000000-0000-4000-8000-000000000005", "b4e3c702-c7fa-595f-a950-3a764254372b", models.UpdateCustomerRequest{Email: &email}, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("duplicate email update accepted", err)
	}
	if _, err := svc.Create("262acc66-6817-5440-bee6-6a5fbe4a2aba", models.CreateCustomerRequest{Name: "Independent", Email: &email}, ""); err != nil {
		t.Fatal("cross-tenant email rejected", err)
	}
	if _, err := db.Exec(`UPDATE subscriptions SET status='active' WHERE id='00000000-0000-4000-8000-000000000002'; UPDATE invoices SET status='paid' WHERE id='00000000-0000-4000-8000-000000000002'`); err != nil {
		t.Fatal(err)
	}
	items, total, err = svc.GetAll("b4e3c702-c7fa-595f-a950-3a764254372b", 1, 10, customerrepo.ListFilter{Search: "pending@example.com", Status: "active"})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatal("paid customer did not become active", total, err)
	}
	inv, err = invoiceRepo.FindByIDAndBusinessID("00000000-0000-4000-8000-000000000002", "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || inv.CheckoutStatus != "" {
		t.Fatal("paid invoice retained checkout warning", inv, err)
	}
}
