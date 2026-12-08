package platformbilling

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// PriceChangeNotice is how long after a Super Admin saves a new price it
// starts to apply: businesses keep paying the old price until then.
const PriceChangeNotice = 30 * 24 * time.Hour

// GraceDays is how long a business keeps full access after its trial ends or
// its paid period runs out without payment. Then it becomes inactive.
const GraceDays = 8

// PlatformPlan is one PayLanggan plan, edited by the Super Admin.
type PlatformPlan struct {
	ID                      string         `db:"id" json:"id"`
	Code                    string         `db:"code" json:"code"`
	Name                    string         `db:"name" json:"name"`
	MonthlyPrice            int64          `db:"monthly_price" json:"monthly_price"`
	TrialDays               int            `db:"trial_days" json:"trial_days"`
	LandingFeatures         pq.StringArray `db:"landing_features" json:"landing_features"`
	IsDefault               bool           `db:"is_default" json:"is_default"`
	Active                  bool           `db:"active" json:"active"`
	SortOrder               int            `db:"sort_order" json:"sort_order"`
	PendingPrice            *int64         `db:"pending_price" json:"pending_price"`
	PendingPriceEffectiveAt *time.Time     `db:"pending_price_effective_at" json:"pending_price_effective_at"`
	CreatedAt               time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt               time.Time      `db:"updated_at" json:"updated_at"`
}

const planColumns = `id,code,name,monthly_price,trial_days,landing_features,is_default,active,sort_order,
 pending_price,pending_price_effective_at,created_at,updated_at`

// PriceAt is the price of a period that starts at start: the scheduled price
// once it is in effect, otherwise the current one.
func (p PlatformPlan) PriceAt(start time.Time) int64 {
	if p.PendingPrice != nil && p.PendingPriceEffectiveAt != nil && !start.Before(*p.PendingPriceEffectiveAt) {
		return *p.PendingPrice
	}
	return p.MonthlyPrice
}

// UpcomingPrice is the highest price a business may be charged from now on:
// the scheduled price when there is one. Auto-debit consent must cover it.
func (p PlatformPlan) UpcomingPrice() int64 {
	if p.PendingPrice != nil && *p.PendingPrice > p.MonthlyPrice {
		return *p.PendingPrice
	}
	return p.MonthlyPrice
}

// DefaultPlan is the plan new businesses start their trial on.
func DefaultPlan(ctx context.Context, q sqlx.QueryerContext) (*PlatformPlan, error) {
	var plan PlatformPlan
	if err := sqlx.GetContext(ctx, q, &plan, `SELECT `+planColumns+` FROM platform_plans WHERE is_default`); err != nil {
		return nil, fmt.Errorf("default platform plan: %w", err)
	}
	return &plan, nil
}

// PlanByID loads one plan.
func PlanByID(ctx context.Context, q sqlx.QueryerContext, id string) (*PlatformPlan, error) {
	var plan PlatformPlan
	err := sqlx.GetContext(ctx, q, &plan, `SELECT `+planColumns+` FROM platform_plans WHERE id=$1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &plan, err
}

// SubscriptionPlan is the plan a business is on.
func SubscriptionPlan(ctx context.Context, q sqlx.QueryerContext, businessID string) (*PlatformPlan, error) {
	var plan PlatformPlan
	err := sqlx.GetContext(ctx, q, &plan, `SELECT `+prefixed("p", planColumns)+` FROM platform_plans p
 JOIN platform_subscriptions s ON s.plan_id=p.id WHERE s.business_id=$1`, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultPlan(ctx, q)
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

// ListPlans returns the plans in display order; onlyActive keeps the ones
// offered on the landing page.
func ListPlans(ctx context.Context, q sqlx.QueryerContext, onlyActive bool) ([]PlatformPlan, error) {
	query := `SELECT ` + planColumns + ` FROM platform_plans`
	if onlyActive {
		query += ` WHERE active`
	}
	query += ` ORDER BY sort_order, created_at, id`
	plans := []PlatformPlan{}
	return plans, sqlx.SelectContext(ctx, q, &plans, query)
}

func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ",")
	for i, part := range parts {
		parts[i] = alias + "." + strings.TrimSpace(part)
	}
	return strings.Join(parts, ",")
}

// ConsentText is the auto-debit agreement for amount, shown next to the
// checkbox and recorded with every consent.
func ConsentText(amount int64) string {
	return fmt.Sprintf("Saya menyetujui pendebitan kartu otomatis sebesar %s setiap bulan selama langganan aktif. Saya dapat membatalkan perpanjangan otomatis melalui Pengaturan.", Rupiah(amount))
}

// Rupiah formats an amount as "Rp300.000".
func Rupiah(amount int64) string {
	negative := amount < 0
	if negative {
		amount = -amount
	}
	digits := fmt.Sprintf("%d", amount)
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if negative {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}

// PublicPlan is a plan as the landing page shows it.
type PublicPlan struct {
	Code                    string     `json:"code"`
	Name                    string     `json:"name"`
	MonthlyPrice            int64      `json:"monthly_price"`
	TrialDays               int        `json:"trial_days"`
	LandingFeatures         []string   `json:"landing_features"`
	PendingPrice            *int64     `json:"pending_price"`
	PendingPriceEffectiveAt *time.Time `json:"pending_price_effective_at"`
}

// PublicPlans lists the active plans for the landing page.
func (s *Service) PublicPlans(ctx context.Context) ([]PublicPlan, error) {
	plans, err := ListPlans(ctx, s.db, true)
	if err != nil {
		return nil, err
	}
	items := make([]PublicPlan, 0, len(plans))
	for _, p := range plans {
		features := []string(p.LandingFeatures)
		if features == nil {
			features = []string{}
		}
		items = append(items, PublicPlan{Code: p.Code, Name: p.Name, MonthlyPrice: p.MonthlyPrice, TrialDays: p.TrialDays,
			LandingFeatures: features, PendingPrice: p.PendingPrice, PendingPriceEffectiveAt: p.PendingPriceEffectiveAt})
	}
	return items, nil
}
