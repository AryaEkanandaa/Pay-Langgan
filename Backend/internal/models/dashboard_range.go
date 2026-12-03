package models

type DashboardRangePoint struct {
	Date                   string  `json:"date" db:"date"`
	Revenue                float64 `json:"revenue" db:"revenue"`
	NewSubscriptions       int     `json:"new_subscriptions" db:"new_subscriptions"`
	CancelledSubscriptions int     `json:"cancelled_subscriptions" db:"cancelled_subscriptions"`
	PaymentsSucceeded      int     `json:"payments_succeeded" db:"payments_succeeded"`
	PaymentsFailed         int     `json:"payments_failed" db:"payments_failed"`
	AutopaySucceeded       int     `json:"autopay_succeeded" db:"autopay_succeeded"`
	AutopayFailed          int     `json:"autopay_failed" db:"autopay_failed"`
}

type DashboardRangeStats struct {
	From          string                    `json:"from"`
	To            string                    `json:"to"`
	Timezone      string                    `json:"timezone"`
	Granularity   string                    `json:"granularity"`
	Series        []DashboardRangePoint     `json:"series"`
	RevenueByPlan []PlanRevenuePoint        `json:"revenue_by_plan"`
	Comparison    *DashboardRangeComparison `json:"comparison,omitempty"`
}

// DashboardRangeTotals sums one period of the range statistics.
type DashboardRangeTotals struct {
	Revenue                float64 `json:"revenue"`
	NewSubscriptions       int     `json:"new_subscriptions"`
	CancelledSubscriptions int     `json:"cancelled_subscriptions"`
	PaymentsSucceeded      int     `json:"payments_succeeded"`
	PaymentsFailed         int     `json:"payments_failed"`
	AutopaySucceeded       int     `json:"autopay_succeeded"`
	AutopayFailed          int     `json:"autopay_failed"`
	PlanRevenue            float64 `json:"plan_revenue"`
}

// DashboardRangeChange is the percentage change from the previous period,
// rounded to one decimal. Nil when the previous value is 0 (no comparison),
// and always nil for revenue fields hidden from Sales.
type DashboardRangeChange struct {
	Revenue                *float64 `json:"revenue"`
	NewSubscriptions       *float64 `json:"new_subscriptions"`
	CancelledSubscriptions *float64 `json:"cancelled_subscriptions"`
	PaymentsSucceeded      *float64 `json:"payments_succeeded"`
	PaymentsFailed         *float64 `json:"payments_failed"`
	AutopaySucceeded       *float64 `json:"autopay_succeeded"`
	AutopayFailed          *float64 `json:"autopay_failed"`
	PlanRevenue            *float64 `json:"plan_revenue"`
}

// DashboardRangeComparison compares the selected range with the period of the
// same length right before it, in the business's time zone.
type DashboardRangeComparison struct {
	PreviousFrom   string                `json:"previous_from"`
	PreviousTo     string                `json:"previous_to"`
	Current        DashboardRangeTotals  `json:"current"`
	Previous       DashboardRangeTotals  `json:"previous"`
	Change         DashboardRangeChange  `json:"change"`
	PreviousSeries []DashboardRangePoint `json:"previous_series"`
}
