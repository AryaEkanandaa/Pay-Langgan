package notifications_test

import (
	"context"
	"errors"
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
	"pay-langgan/internal/models"
	notificationsvc "pay-langgan/internal/services/notifications"
	"pay-langgan/internal/utils"
)

const (
	business = "b4e3c702-c7fa-595f-a950-3a764254372b"
	other    = "262acc66-6817-5440-bee6-6a5fbe4a2aba"
	adminA   = "00000000-0000-4000-8000-000000000001"
	adminB   = "00000000-0000-4000-8000-000000000002"
	finance  = "00000000-0000-4000-8000-000000000003"
	sales    = "00000000-0000-4000-8000-000000000004"
)

// testDB runs every migration in a throwaway schema (DASHBOARD_INTEGRATION=1).
func testDB(t *testing.T) *database.DB {
	t.Helper()
	if os.Getenv("DASHBOARD_INTEGRATION") != "1" {
		t.Skip("set DASHBOARD_INTEGRATION=1 for isolated PostgreSQL tests")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal("connect integration database:", err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := fmt.Sprintf("notifications_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s", cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	db := &database.DB{DB: pool}
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, readErr := os.ReadFile(file)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if _, err := db.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	return db
}

func TestCountsPostgres(t *testing.T) {
	db := testDB(t)
	exec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO businesses(id,name) VALUES($1,'Studio'),($2,'Other')`, business, other)
	exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
	($1,$5,'Admin A','a@example.invalid','unused','admin'),
	($2,$5,'Admin B','b@example.invalid','unused','admin'),
	($3,$5,'Finance','f@example.invalid','unused','finance'),
	($4,$5,'Sales','s@example.invalid','unused','sales')`, adminA, adminB, finance, sales, business)
	exec(`UPDATE users SET activity_last_seen_at=NOW()-INTERVAL '1 hour', webhook_logs_last_seen_at=NOW()-INTERVAL '1 hour'`)
	exec(`INSERT INTO pricing_approvals(business_id,entity_type,entity_id,change,status,decided_at) VALUES
	($1,'plan',gen_random_uuid(),'{"after":{}}','pending',NULL),
	($1,'coupon',gen_random_uuid(),'{"after":{}}','pending',NULL),
	($1,'plan',gen_random_uuid(),'{"after":{}}','approved',NOW()),
	($2,'plan',gen_random_uuid(),'{"after":{}}','pending',NULL)`, business, other)
	exec(`INSERT INTO audit_logs(business_id,user_id,action,entity_type,created_at) VALUES
	($1,$2,'plan.update','plan',NOW()-INTERVAL '2 hours'),
	($1,$3,'plan.update','plan',NOW()-INTERVAL '1 minute'),
	($1,$2,'plan.update','plan',NOW()-INTERVAL '1 minute'),
	($1,NULL,'invoice.paid','invoice',NOW()-INTERVAL '1 minute'),
	($4,NULL,'invoice.paid','invoice',NOW()-INTERVAL '1 minute')`, business, adminA, sales, other)
	exec(`INSERT INTO business_webhook_logs(business_id,provider,status,http_status,received_at) VALUES
	($1,'xendit','failed',401,NOW()-INTERVAL '1 minute'),($2,'midtrans','accepted',200,NOW()-INTERVAL '1 minute')`, business, other)

	service := notificationsvc.NewService(db)
	ctx := context.Background()
	counts := func(user string, role models.Role) *notificationsvc.Counts {
		t.Helper()
		result, err := service.Counts(ctx, business, user, role)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	// Admin A: two pending approvals; their own entry is not new, the sales
	// and system entries are; one webhook.
	if got := counts(adminA, models.RoleAdmin); got.Approvals != 2 || got.Activity != 2 || got.Webhooks != 1 {
		t.Fatalf("admin A: %+v", got)
	}
	if got := counts(adminB, models.RoleAdmin); got.Approvals != 2 || got.Activity != 3 || got.Webhooks != 1 {
		t.Fatalf("admin B: %+v", got)
	}
	if got := counts(finance, models.RoleFinance); got.Approvals != 0 || got.Activity != 3 || got.Webhooks != 0 {
		t.Fatalf("finance sees only activity: %+v", got)
	}
	if got := counts(sales, models.RoleSales); got.Approvals != 0 || got.Activity != 0 || got.Webhooks != 0 {
		t.Fatalf("sales sees nothing: %+v", got)
	}
	if _, err := service.Counts(ctx, other, adminA, models.RoleAdmin); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatal("cross-tenant user accepted", err)
	}

	// An entry written while the page loads stays new after marking.
	first := counts(adminB, models.RoleAdmin)
	exec(`INSERT INTO audit_logs(business_id,user_id,action,entity_type,created_at) VALUES($1,$2,'plan.update','plan',$3)`, business, adminA, first.CheckedAt.Add(time.Microsecond))
	seen, err := service.MarkActivitySeen(ctx, business, adminB, models.RoleAdmin, first.CheckedAt)
	if err != nil || seen.Activity != 1 {
		t.Fatalf("arrival during load was lost: %+v %v", seen, err)
	}
	if got := counts(finance, models.RoleFinance); got.Activity != 4 {
		t.Fatalf("another user's cursor moved: %+v", got)
	}
	seen, err = service.MarkActivitySeen(ctx, business, adminB, models.RoleAdmin, seen.CheckedAt)
	if err != nil || seen.Activity != 0 {
		t.Fatalf("read count: %+v %v", seen, err)
	}
	// Older device: cursor does not move back.
	seen, err = service.MarkActivitySeen(ctx, business, adminB, models.RoleAdmin, time.Now().Add(-24*time.Hour))
	if err != nil || seen.Activity != 0 {
		t.Fatalf("cursor moved backwards: %+v %v", seen, err)
	}
	var cursor time.Time
	if _, err = service.MarkActivitySeen(ctx, business, adminB, models.RoleAdmin, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = db.Get(&cursor, `SELECT activity_last_seen_at FROM users WHERE id=$1`, adminB); err != nil || cursor.After(time.Now().Add(time.Minute)) {
		t.Fatal("future cursor accepted", cursor, err)
	}
	if _, err = service.MarkActivitySeen(ctx, other, adminB, models.RoleAdmin, time.Now()); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatal("cross-tenant update accepted", err)
	}
	if _, err = service.MarkActivitySeen(ctx, business, adminB, models.RoleAdmin, time.Time{}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatal("empty cursor accepted", err)
	}

	// Deciding an approval lowers the count.
	exec(`UPDATE pricing_approvals SET status='approved', decided_at=NOW() WHERE business_id=$1 AND entity_type='coupon'`, business)
	if got := counts(adminA, models.RoleAdmin); got.Approvals != 1 {
		t.Fatalf("decided approval still counted: %+v", got)
	}
}
