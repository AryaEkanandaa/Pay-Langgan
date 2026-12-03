package revenue

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/lib/pq"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	revenuerepo "pay-langgan/internal/repositories/revenue"
)

func day(t *testing.T, value string, location *time.Location) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02", value, location)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestPreviousRange(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Makassar")
	for _, test := range []struct{ from, to, grain, prevFrom, prevTo string }{
		{"2026-11-04", "2026-12-03", "day", "2026-10-05", "2026-11-03"},   // Harian: 30 days
		{"2026-09-04", "2026-12-03", "week", "2026-06-04", "2026-09-03"},  // 3 months
		{"2026-06-04", "2026-12-03", "month", "2025-12-04", "2026-06-03"}, // 6 months
		{"2025-12-04", "2026-12-03", "month", "2024-12-04", "2025-12-03"}, // 12 months
		{"2026-03-01", "2026-05-31", "month", "2025-12-01", "2026-02-28"}, // calendar quarter
		{"2026-06-01", "2026-08-31", "month", "2026-03-01", "2026-05-31"}, // month ends
		{"2026-12-01", "2026-12-03", "day", "2026-11-28", "2026-11-30"},   // custom 3 days
	} {
		start, end := day(t, test.from, location), day(t, test.to, location).AddDate(0, 0, 1)
		prevStart, prevEnd := PreviousRange(start, end, test.grain)
		got := prevStart.Format("2006-01-02") + ".." + prevEnd.AddDate(0, 0, -1).Format("2006-01-02")
		if got != test.prevFrom+".."+test.prevTo || prevStart.Location() != location {
			t.Errorf("%s..%s: previous %s, want %s..%s", test.from, test.to, got, test.prevFrom, test.prevTo)
		}
	}
}

func TestPercentChange(t *testing.T) {
	if PercentChange(10, 0) != nil || PercentChange(0, 0) != nil {
		t.Fatal("previous 0 must give nil, not infinity")
	}
	for _, test := range []struct{ cur, prev, want float64 }{{112, 100, 12}, {50, 100, -50}, {0, 40, -100}, {1, 3, -66.7}} {
		if got := PercentChange(test.cur, test.prev); got == nil || *got != test.want {
			t.Errorf("PercentChange(%v,%v) = %v, want %v", test.cur, test.prev, got, test.want)
		}
	}
}

func TestComparisonRedactsSales(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	current := []models.DashboardRangePoint{{Date: "2026-12-01", Revenue: 500, NewSubscriptions: 2, PaymentsSucceeded: 1}}
	previous := []models.DashboardRangePoint{{Date: "2026-11-01", Revenue: 250, NewSubscriptions: 1, PaymentsSucceeded: 1}}
	plans := []models.PlanRevenuePoint{{Amount: 500}}
	admin := buildComparison(now, now, current, previous, plans, plans, false)
	if admin.Change.Revenue == nil || *admin.Change.Revenue != 100 || *admin.Change.NewSubscriptions != 100 || admin.Change.PlanRevenue == nil {
		t.Fatalf("admin comparison: %+v", admin.Change)
	}
	sales := buildComparison(now, now, current, previous, nil, nil, true)
	if sales.Change.Revenue != nil || sales.Change.PaymentsSucceeded != nil || sales.Current.Revenue != 0 || sales.Previous.Revenue != 0 || sales.PreviousSeries[0].Revenue != 0 || sales.PreviousSeries[0].PaymentsSucceeded != 0 {
		t.Fatalf("sales comparison leaks revenue: %+v", sales)
	}
	if sales.Change.NewSubscriptions == nil || *sales.Change.NewSubscriptions != 100 {
		t.Fatalf("sales keeps subscription counts: %+v", sales.Change)
	}
}

// Run with DASHBOARD_INTEGRATION=1: compares a 30-day range with the 30 days
// before it in the business time zone, keeps the cached summary and redacts Sales.
func TestRangeComparisonPostgres(t *testing.T) {
	if os.Getenv("DASHBOARD_INTEGRATION") != "1" {
		t.Skip("set DASHBOARD_INTEGRATION=1; isolated temporary schema only")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	admin, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("dashboard_cmp_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
	pool, err := sqlx.Connect("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s", cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	db := &database.DB{DB: pool}
	// Payment 3 is at 2026-11-04 00:30 WITA (16:30 UTC the day before): it
	// belongs to the current range in the business zone, not the previous one.
	if _, err = db.Exec(`CREATE TABLE businesses(id text,meta jsonb);
 CREATE TABLE customers(id int,business_id text);
 CREATE TABLE subscriptions(id int,customer_id int,plan_id int,created_at timestamp,end_date timestamp,status text);
 CREATE TABLE plans(id int,name text);
 CREATE TABLE invoices(id int,subscription_id int);
 CREATE TABLE payments(id int,invoice_id int,paid_at timestamp,created_at timestamp,status text,amount numeric);
 CREATE TABLE autopay_charges(payment_id int,status text,updated_at timestamp);
 INSERT INTO businesses VALUES ('tenant','{"timezone":"Asia/Makassar"}');
 INSERT INTO customers VALUES(1,'tenant');
 INSERT INTO plans VALUES(1,'Plan');
 INSERT INTO subscriptions VALUES(1,1,1,'2026-10-20 02:00',NULL,'active'),(2,1,1,'2026-11-20 02:00',NULL,'active'),(3,1,1,'2026-11-21 02:00',NULL,'active');
 INSERT INTO invoices VALUES(1,1);
 INSERT INTO payments VALUES(1,1,'2026-10-10 02:00','2026-10-10 02:00','success',100000),
 (2,1,'2026-11-25 02:00','2026-11-25 02:00','success',80000),
 (3,1,'2026-11-03 16:30','2026-11-03 16:30','success',40000);`); err != nil {
		t.Fatal(err)
	}
	var loads atomic.Int32
	s := NewDashboardService(revenuerepo.NewDashboardRepository(db))
	s.cacheTTL = time.Minute
	s.load = func(string) (*models.DashboardSummary, error) {
		loads.Add(1)
		return &models.DashboardSummary{MRR: 150000, ActiveCustomers: 1}, nil
	}
	location, _ := time.LoadLocation("Asia/Makassar")
	summary, err := s.GetRangeSummary("tenant", "2026-11-04", "2026-12-03", "day", location, models.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	cmp := summary.RangeStats.Comparison
	if cmp == nil || cmp.PreviousFrom != "2026-10-05" || cmp.PreviousTo != "2026-11-03" {
		t.Fatalf("previous period: %+v", cmp)
	}
	if cmp.Current.Revenue != 120000 || cmp.Previous.Revenue != 100000 || cmp.Change.Revenue == nil || *cmp.Change.Revenue != 20 {
		t.Fatalf("revenue comparison: current %v previous %v change %v", cmp.Current.Revenue, cmp.Previous.Revenue, cmp.Change.Revenue)
	}
	if cmp.Current.NewSubscriptions != 2 || cmp.Previous.NewSubscriptions != 1 || *cmp.Change.NewSubscriptions != 100 {
		t.Fatalf("subscription comparison: %+v", cmp)
	}
	if cmp.Change.CancelledSubscriptions != nil || cmp.Change.PaymentsFailed != nil {
		t.Fatal("no previous value must give nil change")
	}
	if len(cmp.PreviousSeries) != 2 || cmp.Current.PlanRevenue != 120000 || cmp.Previous.PlanRevenue != 100000 {
		t.Fatalf("previous series / plan revenue: %+v", cmp)
	}

	sales, err := s.GetRangeSummary("tenant", "2026-11-04", "2026-12-03", "day", location, models.RoleSales)
	if err != nil {
		t.Fatal(err)
	}
	sc := sales.RangeStats.Comparison
	if sales.MRR != 0 || sc.Current.Revenue != 0 || sc.Previous.Revenue != 0 || sc.Change.Revenue != nil || sc.Change.PlanRevenue != nil {
		t.Fatalf("sales sees revenue: mrr=%v %+v", sales.MRR, sc)
	}
	for _, point := range sc.PreviousSeries {
		if point.Revenue != 0 || point.PaymentsSucceeded != 0 {
			t.Fatalf("sales previous series leaks revenue: %+v", point)
		}
	}
	if *sc.Change.NewSubscriptions != 100 {
		t.Fatal("sales keeps subscription comparison")
	}
	if loads.Load() != 1 {
		t.Fatalf("summary cache not reused: %d loads", loads.Load())
	}
}
