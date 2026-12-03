package revenue

import (
	"math"
	"time"

	"pay-langgan/internal/models"
)

// addMonthsClamped moves a date by whole months, keeping the day but clamping
// it to the last day of the target month (31 Mar - 1 month = 28/29 Feb). This
// matches addMonths in the frontend's dashboardPeriod.ts.
func addMonthsClamped(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, day.Location())
	last := first.AddDate(0, 1, -1).Day()
	d := day.Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, day.Location())
}

// PreviousRange returns the period of the same length right before
// [start, end). start and end are local midnights; end is exclusive.
//
// A weekly or monthly range of whole months (the 3/6/12-month tabs: from =
// to - N months + 1 day) is compared with the N months before it, so the
// buckets line up. Daily ranges (the 30-day tab) and any other range are
// shifted by their number of days.
func PreviousRange(start, end time.Time, granularity string) (time.Time, time.Time) {
	last := end.AddDate(0, 0, -1)
	for months := 1; granularity != "day" && months <= 24; months++ {
		if addMonthsClamped(last, -months).AddDate(0, 0, 1).Equal(start) {
			return addMonthsClamped(start, -months), start
		}
	}
	days := int(math.Round(end.Sub(start).Hours() / 24))
	return start.AddDate(0, 0, -days), start
}

func sumRange(series []models.DashboardRangePoint, plans []models.PlanRevenuePoint) models.DashboardRangeTotals {
	var totals models.DashboardRangeTotals
	for _, point := range series {
		totals.Revenue += point.Revenue
		totals.NewSubscriptions += point.NewSubscriptions
		totals.CancelledSubscriptions += point.CancelledSubscriptions
		totals.PaymentsSucceeded += point.PaymentsSucceeded
		totals.PaymentsFailed += point.PaymentsFailed
		totals.AutopaySucceeded += point.AutopaySucceeded
		totals.AutopayFailed += point.AutopayFailed
	}
	for _, plan := range plans {
		totals.PlanRevenue += plan.Amount
	}
	return totals
}

// PercentChange returns the change from previous to current in percent,
// rounded to one decimal, or nil when previous is 0 (never infinity).
func PercentChange(current, previous float64) *float64 {
	if previous == 0 || math.IsNaN(previous) || math.IsNaN(current) {
		return nil
	}
	value := math.Round((current-previous)/math.Abs(previous)*1000) / 10
	return &value
}

func buildComparison(prevStart, prevEnd time.Time, current, previous []models.DashboardRangePoint,
	currentPlans, previousPlans []models.PlanRevenuePoint, sales bool) *models.DashboardRangeComparison {
	cur := sumRange(current, currentPlans)
	prev := sumRange(previous, previousPlans)
	count := func(a, b int) *float64 { return PercentChange(float64(a), float64(b)) }
	change := models.DashboardRangeChange{
		NewSubscriptions:       count(cur.NewSubscriptions, prev.NewSubscriptions),
		CancelledSubscriptions: count(cur.CancelledSubscriptions, prev.CancelledSubscriptions),
	}
	if sales {
		// Revenue and payment figures stay hidden from Sales, as in the summary.
		cur = models.DashboardRangeTotals{NewSubscriptions: cur.NewSubscriptions, CancelledSubscriptions: cur.CancelledSubscriptions}
		prev = models.DashboardRangeTotals{NewSubscriptions: prev.NewSubscriptions, CancelledSubscriptions: prev.CancelledSubscriptions}
		previous = redactSeries(previous)
	} else {
		change.Revenue = PercentChange(cur.Revenue, prev.Revenue)
		change.PaymentsSucceeded = count(cur.PaymentsSucceeded, prev.PaymentsSucceeded)
		change.PaymentsFailed = count(cur.PaymentsFailed, prev.PaymentsFailed)
		change.AutopaySucceeded = count(cur.AutopaySucceeded, prev.AutopaySucceeded)
		change.AutopayFailed = count(cur.AutopayFailed, prev.AutopayFailed)
		change.PlanRevenue = PercentChange(cur.PlanRevenue, prev.PlanRevenue)
	}
	return &models.DashboardRangeComparison{
		PreviousFrom:   prevStart.Format("2006-01-02"),
		PreviousTo:     prevEnd.AddDate(0, 0, -1).Format("2006-01-02"),
		Current:        cur,
		Previous:       prev,
		Change:         change,
		PreviousSeries: previous,
	}
}

func redactSeries(series []models.DashboardRangePoint) []models.DashboardRangePoint {
	result := make([]models.DashboardRangePoint, len(series))
	for i, point := range series {
		result[i] = models.DashboardRangePoint{Date: point.Date, NewSubscriptions: point.NewSubscriptions, CancelledSubscriptions: point.CancelledSubscriptions}
	}
	return result
}
