package platformadmin

import (
	"context"
	"os"
	"testing"
	"time"
)

// Run with PLATFORM_BILLING_INTEGRATION=1. The Super Admin reads the platform
// trend charts (revenue booked and businesses signed up) over a range, counted
// in UTC, with a comparison against the period right before it.
func TestPlatformTrendsPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	ctx := context.Background()
	svc := NewService(db, nil)

	// A platform invoice paid today, so revenue lands in the current month.
	if _, err := owner.Exec(`INSERT INTO platform_invoices(business_id,period_start,period_end,amount,status,due_date,paid_at)
 VALUES ($1,(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 month',500000,'paid',(NOW() AT TIME ZONE 'UTC'),(NOW() AT TIME ZONE 'UTC'))`, bizOne); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	to := now.Format("2006-01-02")
	from := now.AddDate(0, -12, 1).Format("2006-01-02")

	t.Run("monthly range sums revenue and signups", func(t *testing.T) {
		trends, err := svc.Trends(ctx, from, to, "month")
		if err != nil {
			t.Fatal(err)
		}
		if trends.From != from || trends.To != to || trends.Timezone != "UTC" || trends.Granularity != "month" {
			t.Fatalf("echo: %+v", trends)
		}
		var revenue int64
		var signups int
		for _, point := range trends.Series {
			revenue += point.Revenue
			signups += point.NewBusinesses
		}
		if revenue != 500000 {
			t.Fatalf("revenue total: got %d, want 500000", revenue)
		}
		if signups != 2 {
			t.Fatalf("signups total: got %d, want 2 (both seeded businesses)", signups)
		}
		if trends.Comparison == nil {
			t.Fatal("comparison missing")
		}
		if trends.Comparison.Current.Revenue != 500000 || trends.Comparison.Current.NewBusinesses != 2 {
			t.Fatalf("comparison current: %+v", trends.Comparison.Current)
		}
	})

	t.Run("daily range is accepted", func(t *testing.T) {
		dailyFrom := now.AddDate(0, 0, -29).Format("2006-01-02")
		if _, err := svc.Trends(ctx, dailyFrom, to, "day"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid range is rejected", func(t *testing.T) {
		if _, err := svc.Trends(ctx, to, from, "month"); err == nil {
			t.Fatal("expected error for from after to")
		}
		if _, err := svc.Trends(ctx, from, to, "century"); err == nil {
			t.Fatal("expected error for bad granularity")
		}
	})
}
