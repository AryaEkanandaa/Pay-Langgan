package revenue

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pay-langgan/internal/models"
)

func cacheTestService(ttl time.Duration, load func(string) (*models.DashboardSummary, error)) (*DashboardService, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	s := &DashboardService{cacheTTL: ttl, now: func() time.Time { return now },
		cache: map[string]cachedSummary{}, loading: map[string]*summaryLoad{}, load: load}
	return s, &now
}

func TestSummaryCacheReusesResultUntilExpiry(t *testing.T) {
	var loads atomic.Int32
	s, now := cacheTestService(10*time.Second, func(string) (*models.DashboardSummary, error) {
		loads.Add(1)
		return &models.DashboardSummary{ActiveCustomers: int(loads.Load())}, nil
	})
	first, _ := s.GetSummary("b1")
	second, _ := s.GetSummary("b1")
	if loads.Load() != 1 || first.ActiveCustomers != second.ActiveCustomers {
		t.Fatalf("expected one load, got %d", loads.Load())
	}
	*now = now.Add(11 * time.Second)
	third, _ := s.GetSummary("b1")
	if loads.Load() != 2 || third.ActiveCustomers != 2 {
		t.Fatalf("expected reload after expiry, loads=%d", loads.Load())
	}
	if _, _ = s.GetSummary("b2"); loads.Load() != 3 {
		t.Fatal("each business must have its own cache entry")
	}
}

func TestSummaryCacheSharesOneLoadForConcurrentRequests(t *testing.T) {
	var loads atomic.Int32
	s, _ := cacheTestService(10*time.Second, func(string) (*models.DashboardSummary, error) {
		loads.Add(1)
		time.Sleep(20 * time.Millisecond)
		return &models.DashboardSummary{}, nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.GetSummary("b1"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if loads.Load() != 1 {
		t.Fatalf("expected one load, got %d", loads.Load())
	}
}

func TestSummaryCacheDoesNotStoreErrors(t *testing.T) {
	fail := true
	s, _ := cacheTestService(10*time.Second, func(string) (*models.DashboardSummary, error) {
		if fail {
			return nil, errors.New("db down")
		}
		return &models.DashboardSummary{ActiveCustomers: 5}, nil
	})
	if _, err := s.GetSummary("b1"); err == nil {
		t.Fatal("expected error")
	}
	fail = false
	summary, err := s.GetSummary("b1")
	if err != nil || summary.ActiveCustomers != 5 {
		t.Fatalf("expected fresh load after error, got %v %v", summary, err)
	}
}

func TestSalesRedactionDoesNotChangeCachedSummary(t *testing.T) {
	s, _ := cacheTestService(10*time.Second, func(string) (*models.DashboardSummary, error) {
		return &models.DashboardSummary{MRR: 100, RevenueByPlan: []models.PlanRevenuePoint{{}}}, nil
	})
	sales, _ := s.GetSummary("b1", models.RoleSales)
	if sales.MRR != 0 || len(sales.RevenueByPlan) != 0 {
		t.Fatal("sales must not see revenue")
	}
	admin, _ := s.GetSummary("b1", models.RoleAdmin)
	if admin.MRR != 100 || len(admin.RevenueByPlan) != 1 {
		t.Fatalf("admin summary was changed by sales redaction: %+v", admin)
	}
	admin.RangeStats = &models.DashboardRangeStats{}
	again, _ := s.GetSummary("b1", models.RoleAdmin)
	if again.RangeStats != nil {
		t.Fatal("changes to a returned summary must not leak into the cache")
	}
}

func TestSummaryCacheCanBeDisabled(t *testing.T) {
	var loads atomic.Int32
	s, _ := cacheTestService(0, func(string) (*models.DashboardSummary, error) {
		loads.Add(1)
		return &models.DashboardSummary{}, nil
	})
	s.GetSummary("b1")
	s.GetSummary("b1")
	if loads.Load() != 2 {
		t.Fatalf("expected no caching, got %d loads", loads.Load())
	}
}
