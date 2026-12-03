package revenue

import (
	"os"
	"strconv"
	"sync"
	"time"

	"pay-langgan/internal/models"
	revenuerepo "pay-langgan/internal/repositories/revenue"
)

// defaultSummaryCacheTTL is how long a computed dashboard summary is reused.
// The summary runs eight aggregate queries; when many users of one business
// open or refresh the dashboard at the same time, they share one computation
// instead of each running all queries. Numbers can lag by at most this long.
// Set DASHBOARD_CACHE_TTL=0 to turn the cache off.
const defaultSummaryCacheTTL = 10 * time.Second

type cachedSummary struct {
	summary models.DashboardSummary
	expires time.Time
}

type summaryLoad struct {
	done    chan struct{}
	summary models.DashboardSummary
	err     error
}

type DashboardService struct {
	repo     *revenuerepo.DashboardRepository
	cacheTTL time.Duration
	now      func() time.Time
	load     func(businessID string) (*models.DashboardSummary, error)

	mu      sync.Mutex
	cache   map[string]cachedSummary
	loading map[string]*summaryLoad
}

func NewDashboardService(repo *revenuerepo.DashboardRepository) *DashboardService {
	ttl := defaultSummaryCacheTTL
	if value, ok := os.LookupEnv("DASHBOARD_CACHE_TTL"); ok {
		if parsed, err := time.ParseDuration(value); err == nil && parsed >= 0 {
			ttl = parsed
		}
	}
	s := &DashboardService{repo: repo, cacheTTL: ttl, now: time.Now,
		cache: map[string]cachedSummary{}, loading: map[string]*summaryLoad{}}
	s.load = s.loadSummary
	return s
}

// GetSummary returns the dashboard summary for a business. The role only
// changes which fields are shown, so the cached summary is shared by all roles
// and redacted on a copy for each request.
func (s *DashboardService) GetSummary(businessID string, roles ...models.Role) (*models.DashboardSummary, error) {
	base, err := s.cachedSummary(businessID)
	if err != nil {
		return nil, err
	}
	summary := base
	if len(roles) > 0 && roles[0] == models.RoleSales {
		redactForSales(&summary)
	}
	return &summary, nil
}

func (s *DashboardService) cachedSummary(businessID string) (models.DashboardSummary, error) {
	if s.cacheTTL <= 0 {
		summary, err := s.load(businessID)
		if err != nil {
			return models.DashboardSummary{}, err
		}
		return *summary, nil
	}
	for {
		s.mu.Lock()
		if entry, ok := s.cache[businessID]; ok && s.now().Before(entry.expires) {
			s.mu.Unlock()
			return entry.summary, nil
		}
		if pending, ok := s.loading[businessID]; ok {
			s.mu.Unlock()
			<-pending.done
			if pending.err != nil {
				return models.DashboardSummary{}, pending.err
			}
			return pending.summary, nil
		}
		pending := &summaryLoad{done: make(chan struct{})}
		s.loading[businessID] = pending
		s.mu.Unlock()

		summary, err := s.load(businessID)

		s.mu.Lock()
		delete(s.loading, businessID)
		if err == nil {
			pending.summary = *summary
			s.cache[businessID] = cachedSummary{summary: *summary, expires: s.now().Add(s.cacheTTL)}
		}
		pending.err = err
		s.mu.Unlock()
		close(pending.done)
		return pending.summary, err
	}
}

func (s *DashboardService) loadSummary(businessID string) (*models.DashboardSummary, error) {
	activeCustomers, err := s.repo.CountActiveCustomers(businessID)
	if err != nil {
		return nil, err
	}
	activeSubscriptions, err := s.repo.CountActiveSubscriptions(businessID)
	if err != nil {
		return nil, err
	}
	mrr, err := s.repo.CalculateMRR(businessID)
	if err != nil {
		return nil, err
	}
	dueInvoices, err := s.repo.CountDueInvoices(businessID)
	if err != nil {
		return nil, err
	}
	monthlyRows, err := s.repo.MonthlyRevenue(businessID)
	if err != nil {
		return nil, err
	}
	yearlyRows, err := s.repo.YearlyRevenue(businessID)
	if err != nil {
		return nil, err
	}
	financials, err := s.repo.Financials(businessID)
	if err != nil {
		return nil, err
	}
	planRevenue, err := s.repo.RevenueByPlan(businessID)
	if err != nil {
		return nil, err
	}

	summary := &models.DashboardSummary{
		ActiveCustomers:        activeCustomers,
		ActiveSubscriptions:    activeSubscriptions,
		MRR:                    mrr,
		DueInvoices:            dueInvoices,
		RevenueThisMonth:       financials.RevenueThisMonth,
		OutstandingAmount:      financials.OutstandingAmount,
		OverdueAmount:          financials.OverdueAmount,
		PaymentsSucceeded:      financials.PaymentsSucceeded,
		PaymentsFailed:         financials.PaymentsFailed,
		AutopaySucceeded:       financials.AutopaySucceeded,
		AutopayFailed:          financials.AutopayFailed,
		NewSubscriptions:       financials.NewSubscriptions,
		CancelledSubscriptions: financials.CancelledSubscriptions,
		RevenueByPlan:          planRevenue,
		MonthlyPerformance:     fillMonthlyPerformance(monthlyRows),
		YearlyBreakdown:        fillYearlyBreakdown(yearlyRows),
	}

	return summary, nil
}

// redactForSales removes revenue data. Sales receives operational metrics only;
// revenue data stays server-side.
func redactForSales(summary *models.DashboardSummary) {
	summary.MRR = 0
	summary.DueInvoices = 0
	summary.RevenueThisMonth = 0
	summary.OutstandingAmount = 0
	summary.OverdueAmount = 0
	summary.PaymentsSucceeded = 0
	summary.PaymentsFailed = 0
	summary.AutopaySucceeded = 0
	summary.AutopayFailed = 0
	summary.RevenueByPlan = []models.PlanRevenuePoint{}
	summary.MonthlyPerformance = []models.MonthlyPerformancePoint{}
	summary.YearlyBreakdown = []models.YearlyBreakdownPoint{}
}

func (s *DashboardService) GetPlatformSummary() (models.PlatformDashboardSummary, error) {
	return s.repo.PlatformSummary()
}

func fillMonthlyPerformance(rows []revenuerepo.MonthlyRevenuePoint) []models.MonthlyPerformancePoint {
	values := make(map[string]float64, len(rows))
	for _, row := range rows {
		values[row.Month] = row.Value
	}

	monthNames := [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agt", "Sep", "Okt", "Nov", "Des"}
	now := time.Now().UTC()
	points := make([]models.MonthlyPerformancePoint, 0, 7)
	for offset := -6; offset <= 0; offset++ {
		month := now.AddDate(0, offset, 0)
		key := month.Format("2006-01")
		points = append(points, models.MonthlyPerformancePoint{
			Month: monthNames[month.Month()-1],
			Value: values[key],
		})
	}
	return points
}

func fillYearlyBreakdown(rows []revenuerepo.YearlyRevenuePoint) []models.YearlyBreakdownPoint {
	values := make(map[string]float64, len(rows))
	for _, row := range rows {
		values[row.Year] = row.Income
	}

	currentYear := time.Now().UTC().Year()
	points := make([]models.YearlyBreakdownPoint, 0, 5)
	for offset := -4; offset <= 0; offset++ {
		year := strconv.Itoa(currentYear + offset)
		points = append(points, models.YearlyBreakdownPoint{
			Year:   year,
			Income: values[year],
		})
	}
	return points
}
