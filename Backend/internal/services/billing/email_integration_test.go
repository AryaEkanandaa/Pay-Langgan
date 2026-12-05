package billing_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"
	"os"
	"path/filepath"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	billingrepo "pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/emailrender/emailrendertest"
	"pay-langgan/internal/utils"
	"strings"
	"sync"
	"testing"
	"time"
)

// Explicit opt-in; only a unique temporary schema is modified. Uses Backend/.env.
func TestInvoiceEmailPostgres(t *testing.T) {
	if os.Getenv("BILLING_INTEGRATION") != "1" {
		t.Skip("set BILLING_INTEGRATION=1 for isolated PostgreSQL tests")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal("connect integration database:", err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("email_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s", cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal("connect schema:", err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(10)
	db := &database.DB{DB: pool}
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(raw), "-- +goose Down")[0]
		if _, err := db.Exec(up); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	exec := func(t *testing.T, query string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(t, `INSERT INTO businesses(id,name,meta) VALUES ('b4e3c702-c7fa-595f-a950-3a764254372b','Kelana','{"invoice":{"auto_send":true,"email_subject":"Invoice {{invoice_number}}"}}'),('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other','{}');
 INSERT INTO services(id,business_id,name) VALUES('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','Workspace');
 INSERT INTO products(id,service_id,name) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Desk');
 INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Professional',100000,'monthly');
 INSERT INTO customers(id,business_id,name,email) VALUES('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','Customer','customer@kelana.invalid');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,billing_cycle,billing_anchor) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','active','2026-10-01','monthly','2026-10-01');`)
	ctx := context.Background()
	repo := billingrepo.NewInvoiceRepository(db)
	svc := billing.NewInvoiceService(db, repo)
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := billing.IssueInvoiceContext(ctx, tx, repo, "00000000-0000-4000-8000-000000000001", start, start.AddDate(0, 1, 0), "monthly", true)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err = tx.Get(&n, `SELECT count(*) FROM invoice_email_deliveries`); err != nil || n != 1 {
		t.Fatalf("auto queue: %d %v", n, err)
	}
	tx.Rollback()
	db.Get(&n, `SELECT count(*) FROM invoice_email_deliveries`)
	if n != 0 {
		t.Fatal("job survived invoice rollback")
	}
	tx, err = db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv, err = billing.IssueInvoiceContext(ctx, tx, repo, "00000000-0000-4000-8000-000000000001", start, start.AddDate(0, 1, 0), "monthly", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.QueueEmail(ctx, inv.ID, "262acc66-6817-5440-bee6-6a5fbe4a2aba", ""); !errors.Is(err, utils.ErrNotFound) {
		t.Fatal("tenant access allowed", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := svc.QueueEmail(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", ""); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	db.Get(&n, `SELECT count(*) FROM invoice_email_deliveries`)
	if n != 1 {
		t.Fatal("duplicate jobs")
	}
	cfg.EmailDeliveryMode = "preview"
	renderer := emailrendertest.New(t)
	cfg.EmailRendererURL = renderer.URL
	cfg.EmailPreviewDir = t.TempDir()
	cfg.APIPublicURL = "https://backend.kelana.invalid"
	if _, err = svc.RunEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	state, err := svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if err != nil || state.Status != "previewed" || state.SentAt != nil {
		t.Fatal("preview claimed sent", state, err)
	}
	content, err := os.ReadFile(filepath.Join(cfg.EmailPreviewDir, fmt.Sprintf("invoice-%s.html", inv.ID)))
	if err != nil || !strings.Contains(string(content), "invoice-issued") || !strings.Contains(string(content), "100000") {
		t.Fatal("preview file invalid", err)
	}
	// A later settings edit must not change the appearance of a queued email.
	var previewName, previewCustomer string
	var snapshot, previewSettings json.RawMessage
	if err = db.Get(&snapshot, `SELECT settings FROM invoice_email_deliveries WHERE invoice_id=$1`, inv.ID); err != nil {
		t.Fatal(err)
	}
	exec(t, `UPDATE businesses SET meta=jsonb_set(meta,'{invoice,footer_note}','"edited after queue"') WHERE id='b4e3c702-c7fa-595f-a950-3a764254372b'`)
	if err = svc.EmailPreviewSettings(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", &previewName, &previewCustomer, &previewSettings); err != nil {
		t.Fatal(err)
	}
	if string(snapshot) != string(previewSettings) || previewName == "" || previewCustomer == "" {
		t.Fatal("preview did not preserve delivery snapshot")
	}
	var token string
	db.Get(&token, `SELECT public_token FROM invoice_email_deliveries WHERE invoice_id=$1`, inv.ID)
	if _, _, _, err = svc.PublicEmailInvoice(ctx, token); err != nil {
		t.Fatal(err)
	}
	exec(t, `UPDATE invoice_email_deliveries SET expires_at=NOW()-INTERVAL '1 second'`)
	if _, _, _, err = svc.PublicEmailInvoice(ctx, token); !errors.Is(err, utils.ErrNotFound) {
		t.Fatal("expired link allowed")
	}
	exec(t, `UPDATE businesses SET meta='{"invoice":{"auto_send":false}}' WHERE id='b4e3c702-c7fa-595f-a950-3a764254372b'`)
	tx, _ = db.BeginTxx(ctx, nil)
	_, err = billing.IssueInvoiceContext(ctx, tx, repo, "00000000-0000-4000-8000-000000000001", start.AddDate(0, 1, 0), start.AddDate(0, 2, 0), "monthly", false)
	if err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	db.Get(&n, `SELECT count(*) FROM invoice_email_deliveries`)
	if n != 1 {
		t.Fatal("auto off ignored")
	}
	// An explicitly retried preview uses the current business settings and recipient.
	exec(t, `UPDATE customers SET email='updated@kelana.invalid' WHERE id='00000000-0000-4000-8000-000000000001'`)
	state, err = svc.QueueEmail(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", "")
	if err != nil || state.Recipient != "updated@kelana.invalid" || state.Status != "queued" {
		t.Fatal("retry stale", state, err)
	}
	// Failing preview storage retries, and the final lease recovers to failed.
	cfg.EmailPreviewDir = filepath.Join(cfg.EmailPreviewDir, "block")
	if err = os.WriteFile(cfg.EmailPreviewDir, []byte("block"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.RunEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	state, _ = svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if state.Status != "queued" || state.LastError == nil {
		t.Fatal("failure retry missing")
	}
	if *state.LastError != "delivery_failed" {
		t.Fatalf("failure code: %s", *state.LastError)
	}
	exec(t, `UPDATE invoice_email_deliveries SET status='sending',attempts=8,next_attempt_at=NOW()-INTERVAL '1 second'`)
	if _, err = svc.RunEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	state, _ = svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if state.Status != "failed" || state.LastError == nil || *state.LastError != "attempts_exhausted" {
		t.Fatal("final lease stuck", state)
	}
	// A paid invoice is never mailed: queueing is refused, and a job queued
	// before the payment is cancelled by the worker.
	exec(t, `UPDATE invoice_email_deliveries SET status='queued',attempts=0,last_error=NULL,next_attempt_at=NOW()`)
	exec(t, `UPDATE invoices SET status='paid' WHERE id=$1`, inv.ID)
	if _, err = svc.QueueEmail(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", ""); !errors.Is(err, billing.ErrInvoiceNotPending) {
		t.Fatal("paid invoice queued", err)
	}
	result, err := svc.RunEmailBatch(ctx, cfg)
	if err != nil || result.Cancelled != 1 {
		t.Fatal("paid invoice job", result, err)
	}
	state, _ = svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if state.Status != "cancelled" || *state.LastError != "invoice_not_pending" {
		t.Fatal("paid invoice email not cancelled", state)
	}
	// A suppressed recipient is not mailed.
	exec(t, `UPDATE invoices SET status='pending' WHERE id=$1`, inv.ID)
	if _, err = svc.QueueEmail(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b", ""); err != nil {
		t.Fatal(err)
	}
	exec(t, `INSERT INTO email_suppressions(email,reason,source) VALUES('updated@kelana.invalid','bounce','test')`)
	if _, err = svc.RunEmailBatch(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	state, _ = svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if state.Status != "cancelled" || *state.LastError != "recipient_suppressed" {
		t.Fatal("suppressed recipient mailed", state)
	}
	// A bounce can be lifted by the business (once); a complaint cannot.
	var deliveryID string
	if err = db.Get(&deliveryID, `SELECT id FROM invoice_email_deliveries WHERE invoice_id=$1`, inv.ID); err != nil {
		t.Fatal(err)
	}
	if err = svc.LiftSuppression(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "invoice", deliveryID, ""); !errors.Is(err, utils.ErrNotFound) {
		t.Fatal("other business lifted a suppression", err)
	}
	if err = svc.LiftSuppression(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "invoice", deliveryID, ""); err != nil {
		t.Fatal(err)
	}
	if err = svc.LiftSuppression(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "invoice", deliveryID, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("lifted twice", err)
	}
	// Once allowed again, the cancelled email can be queued again.
	if err = svc.RetryCustomerEmail(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "invoice", deliveryID, ""); err != nil {
		t.Fatal("suppressed email not retried", err)
	}
	state, _ = svc.EmailStatus(ctx, inv.ID, "b4e3c702-c7fa-595f-a950-3a764254372b")
	if state.Status != "queued" {
		t.Fatal("retried email not queued", state)
	}
	exec(t, `INSERT INTO email_suppressions(email,reason,source) VALUES('updated@kelana.invalid','complaint','test')`)
	if err = svc.LiftSuppression(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "invoice", deliveryID, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatal("complaint lifted by a business", err)
	}
	var audits int
	if err = db.Get(&audits, `SELECT count(*) FROM audit_logs WHERE action='queue_invoice_email' AND entity_id=$1`, inv.ID); err != nil || audits < 2 {
		t.Fatal("queue_invoice_email not audited", audits, err)
	}
}
