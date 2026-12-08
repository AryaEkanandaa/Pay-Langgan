package retention

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
)

const (
	biz  = "b4e3c702-c7fa-595f-a950-3a764254372b"
	sub  = "00000000-0000-4000-8000-000000000001"
	cust = "00000000-0000-4000-8000-000000000001"
)

// retentionTestDB creates a unique schema with every migration applied and
// returns an owner pool (for setup) and a pool on the paylanggan_worker role,
// the role the retention job runs as. Only that schema is modified.
func retentionTestDB(t *testing.T) (owner, worker *database.DB) {
	t.Helper()
	if os.Getenv("BILLING_INTEGRATION") != "1" {
		t.Skip("set BILLING_INTEGRATION=1 for isolated PostgreSQL tests")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal("connect integration database:", err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("retention_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	pool := func(options string) *database.DB {
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c TimeZone=UTC %s'",
			cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, options)
		conn, err := sqlx.Connect("postgres", dsn)
		if err != nil {
			t.Fatal("connect schema:", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return &database.DB{DB: conn}
	}
	owner = pool("")
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	mustExec(t, owner, `INSERT INTO businesses(id,name) VALUES ('`+biz+`','Kelana');
 INSERT INTO services(id,business_id,name) VALUES('00000000-0000-4000-8000-000000000001','`+biz+`','Workspace');
 INSERT INTO products(id,service_id,name) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Desk');
 INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000001','Pro',100000,'monthly');
 INSERT INTO customers(id,business_id,name,email) VALUES('`+cust+`','`+biz+`','Customer','customer@kelana.invalid');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date,billing_cycle,billing_anchor) VALUES('`+sub+`','`+cust+`','00000000-0000-4000-8000-000000000001','active','2025-01-01','monthly','2025-01-01');`)
	return owner, pool("-c role=paylanggan_worker")
}

func mustExec(t *testing.T, db *database.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestRetentionPostgres(t *testing.T) {
	owner, worker := retentionTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	day := 24 * time.Hour

	// Deliveries: one invoice email and one payment confirmation per invoice
	// (email_deliveries is unique per event_type and invoice_id).
	type delivery struct {
		key                string
		status             string
		created, sent      time.Time // zero sent = not sent
		expires            time.Time
		wantHTML, wantKept bool
	}
	deliveries := []delivery{
		{key: "html-old", status: "sent", created: now.Add(-100 * day), sent: now.Add(-91 * day), expires: now.Add(day), wantHTML: false, wantKept: true},
		{key: "html-recent", status: "sent", created: now.Add(-100 * day), sent: now.Add(-89 * day), expires: now.Add(day), wantHTML: true, wantKept: true},
		{key: "failed-old", status: "failed", created: now.Add(-400 * day), expires: now.Add(-300 * day), wantHTML: true, wantKept: false},
		{key: "sent-year", status: "sent", created: now.Add(-366 * day), sent: now.Add(-366 * day), expires: now.Add(-276 * day), wantHTML: false, wantKept: false},
		{key: "sent-under-year", status: "sent", created: now.Add(-364 * day), sent: now.Add(-364 * day), expires: now.Add(-274 * day), wantHTML: false, wantKept: true},
		{key: "link-still-valid", status: "sent", created: now.Add(-400 * day), sent: now.Add(-400 * day), expires: now.Add(day), wantHTML: false, wantKept: true},
		{key: "queued-old", status: "queued", created: now.Add(-400 * day), expires: now.Add(-300 * day), wantHTML: true, wantKept: true},
	}
	for i, d := range deliveries {
		invoice := fmt.Sprintf("00000000-0000-4000-9000-%012d", i+1)
		var sent any
		if !d.sent.IsZero() {
			sent = d.sent
		}
		mustExec(t, owner, `INSERT INTO invoices(id,subscription_id,invoice_number,amount,status,due_date) VALUES($1,$2,$3,100,'paid',$4)`,
			invoice, sub, "INV-"+d.key, d.created)
		mustExec(t, owner, `INSERT INTO email_deliveries(event_type,invoice_id,subscription_id,business_id,business_name,customer_name,recipient,settings,status,created_at,sent_at,expires_at,rendered_html,token_nonce)
 VALUES('invoice_issued',$1,$2,$3,'Kelana','Customer','customer@kelana.invalid','{}',$4,$5,$6,$7,'<p>'||$8||'</p>',decode(md5(random()::text)||md5(random()::text),'hex'))`, invoice, sub, biz, d.status, d.created, sent, d.expires, d.key)
		mustExec(t, owner, `INSERT INTO email_deliveries(event_type,invoice_id,subscription_id,business_id,business_name,customer_name,recipient,settings,snapshot,status,created_at,sent_at,expires_at,rendered_html,token_nonce)
 VALUES('payment_succeeded',$1,$2,$3,'Kelana','Customer','customer@kelana.invalid','{}','{}',$4,$5,$6,$7,'<p>'||$8||'</p>',decode(md5(random()::text)||md5(random()::text),'hex'))`, invoice, sub, biz, d.status, d.created, sent, d.expires, d.key)
	}
	// Webhook logs (TIMESTAMPTZ) and events (UTC TIMESTAMP).
	mustExec(t, owner, `INSERT INTO business_webhook_logs(business_id,provider,status,http_status,reference_id,received_at) VALUES
 ($1,'xendit','accepted',200,'log-old',$2),($1,'xendit','accepted',200,'log-recent',$3)`, biz, now.Add(-91*day), now.Add(-89*day))
	mustExec(t, owner, `INSERT INTO webhook_events(provider,event_type,reference_id,payload,business_id,processed,processed_at,received_at,created_at,dead_letter_at) VALUES
 ('xendit','paid','ev-old',  '{}',$1,TRUE, ($2::timestamptz AT TIME ZONE 'UTC'),($2::timestamptz AT TIME ZONE 'UTC'),($2::timestamptz AT TIME ZONE 'UTC'),NULL),
 ('xendit','paid','ev-recent','{}',$1,TRUE, ($3::timestamptz AT TIME ZONE 'UTC'),($3::timestamptz AT TIME ZONE 'UTC'),($3::timestamptz AT TIME ZONE 'UTC'),NULL),
 ('xendit','paid','ev-unprocessed','{}',$1,FALSE,NULL,($2::timestamptz AT TIME ZONE 'UTC'),($2::timestamptz AT TIME ZONE 'UTC'),NULL),
 ('xendit','paid','ev-dead','{}',$1,FALSE,NULL,($2::timestamptz AT TIME ZONE 'UTC'),($2::timestamptz AT TIME ZONE 'UTC'),($2::timestamptz AT TIME ZONE 'UTC'))`,
		biz, now.Add(-91*day), now.Add(-89*day))

	// Sign-in sessions: removed 30 days after they expire (created_at must
	// precede expires_at).
	mustExec(t, owner, `INSERT INTO users(id,business_id,name,email,password,role) VALUES('00000000-0000-4000-8000-0000000000a1',$1,'Admin','admin@kelana.invalid','x','admin')`, biz)
	mustExec(t, owner, `INSERT INTO user_sessions(user_id,created_at,expires_at) VALUES
 ('00000000-0000-4000-8000-0000000000a1',$1,$2),('00000000-0000-4000-8000-0000000000a1',$3,$4)`,
		now.Add(-40*day), now.Add(-31*day), now.Add(-38*day), now.Add(-29*day))

	// Batch size 1 exercises the batch loop: every step needs several rounds.
	svc := NewService(worker)
	svc.pause = 0
	result, err := svc.Run(ctx, now, 1)
	if err != nil {
		t.Fatal(err)
	}
	// html-old for both events; sent-year/link-still-valid/sent-under-year
	// were sent over 90 days ago too.
	want := Result{HTMLCleared: 8, DeliveriesDeleted: 4, WebhookLogsDeleted: 1, WebhookEventsDeleted: 1, SessionsDeleted: 1}
	if result != want {
		t.Fatalf("result = %+v, want %+v", result, want)
	}
	for _, event := range []string{"invoice_issued", "payment_succeeded"} {
		for _, d := range deliveries {
			var rows []struct {
				HTML *string `db:"rendered_html"`
			}
			if err := owner.Select(&rows, `SELECT d.rendered_html FROM email_deliveries d JOIN invoices i ON i.id=d.invoice_id WHERE d.event_type=$1 AND i.invoice_number=$2`, event, "INV-"+d.key); err != nil {
				t.Fatal(err)
			}
			if kept := len(rows) == 1; kept != d.wantKept {
				t.Errorf("%s %s kept=%v, want %v", event, d.key, kept, d.wantKept)
				continue
			}
			if d.wantKept && (rows[0].HTML != nil) != d.wantHTML {
				t.Errorf("%s %s has html=%v, want %v", event, d.key, rows[0].HTML != nil, d.wantHTML)
			}
		}
	}
	var refs []string
	if err := owner.Select(&refs, `SELECT reference_id FROM business_webhook_logs ORDER BY 1`); err != nil || strings.Join(refs, ",") != "log-recent" {
		t.Fatalf("webhook logs left: %v %v", refs, err)
	}
	refs = nil
	if err := owner.Select(&refs, `SELECT reference_id FROM webhook_events ORDER BY 1`); err != nil || strings.Join(refs, ",") != "ev-dead,ev-recent,ev-unprocessed" {
		t.Fatalf("webhook events left: %v %v", refs, err)
	}
	var sessions int
	if err := owner.Get(&sessions, `SELECT COUNT(*) FROM user_sessions`); err != nil || sessions != 1 {
		t.Fatalf("sessions left: %d %v", sessions, err)
	}
	// Invoices themselves are never touched.
	var invoices int
	if err := owner.Get(&invoices, `SELECT COUNT(*) FROM invoices`); err != nil || invoices != len(deliveries) {
		t.Fatalf("invoices = %d %v", invoices, err)
	}

	// A second run finds nothing left.
	again, err := svc.Run(ctx, now, 500)
	if err != nil || !again.Empty() {
		t.Fatalf("second run: %+v %v", again, err)
	}
}

// The retention statements use the partial indexes of migrations 74 and 77.
func TestRetentionIndexesExistPostgres(t *testing.T) {
	owner, _ := retentionTestDB(t)
	var names []string
	if err := owner.Select(&names, `SELECT indexname FROM pg_indexes WHERE schemaname=current_schema() AND indexname IN
 ('idx_email_deliveries_rendered_sent','idx_email_deliveries_finished_created',
  'idx_business_webhook_logs_received','idx_webhook_events_processed_at') ORDER BY 1`); err != nil {
		t.Fatal(err)
	}
	if len(names) != 4 {
		t.Fatalf("retention indexes = %v", names)
	}
}
