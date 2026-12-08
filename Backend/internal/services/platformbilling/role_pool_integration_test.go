package platformbilling

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// A business's PayLanggan subscription checkout runs on the worker pool
// (cmd/api buildApp): the tenant role may only read platform_* tables.
func TestBusinessCheckoutNeedsWorkerRolePostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	const biz, admin = "88d5537c-e7c5-5f08-a2fa-d1b989a1e1e2", "00000000-0000-4000-8000-000000000001"
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('` + biz + `','One');
INSERT INTO users(id,business_id,name,email,password,role) VALUES ('` + admin + `','` + biz + `','Owner','owner@example.com','unused','admin')`); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	pool := func(options string) *database.DB {
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='%s'",
			cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, options)
		conn, err := sqlx.Connect("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return &database.DB{DB: conn}
	}
	service := func(db *database.DB) *Service {
		svc, err := NewService(db, &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}, "https://app.invalid", "https://app.invalid")
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}
	ctx := context.Background()

	tenant := service(pool("-c role=paylanggan_tenant -c app.business_id=" + biz))
	_, err := tenant.Start(ctx, biz, admin, true)
	var pg *pq.Error
	if !errors.As(err, &pg) || pg.Code != "42501" {
		t.Fatalf("tenant role wrote PayLanggan billing: %v", err)
	}

	worker := service(pool("-c role=paylanggan_worker"))
	checkout, err := worker.Start(ctx, biz, admin, true)
	if err != nil {
		t.Fatalf("checkout on the worker role: %v", err)
	}
	if status, err := worker.Status(ctx, biz); err != nil || status.Status != "pending" {
		t.Fatalf("status on the worker role: %+v %v", status, err)
	}
	if invoices, err := worker.Invoices(ctx, biz); err != nil || len(invoices) != 1 || invoices[0].ID != checkout.InvoiceID {
		t.Fatalf("invoices on the worker role: %+v %v", invoices, err)
	}
	// The printed copy is read on the worker pool, and only for the business's own invoice.
	if doc, err := worker.InvoiceDocument(ctx, biz, checkout.InvoiceID); err != nil || doc.Seller.Name == "" || doc.Invoice.BusinessEmail != "owner@example.com" {
		t.Fatalf("invoice document on the worker role: %+v %v", doc, err)
	}
	if _, err := worker.InvoiceDocument(ctx, "00000000-0000-4000-8000-0000000000aa", checkout.InvoiceID); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("another business read the invoice: %v", err)
	}
	// The tenant still reads its own billing.
	if status, err := tenant.Status(ctx, biz); err != nil || status.Status != "pending" {
		t.Fatalf("status on the tenant role: %+v %v", status, err)
	}
}
