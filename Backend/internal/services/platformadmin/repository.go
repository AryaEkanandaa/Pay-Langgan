package platformadmin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/database"
)

// Time columns: TIMESTAMP columns hold UTC wall-clock time, so they are
// compared with NOW() AT TIME ZONE 'UTC'. Every pool also runs with
// TimeZone=UTC (see database.newScoped).

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Overview(ctx context.Context) (*Overview, error) {
	o := Overview{Series: []MonthPoint{}, Attention: []AttentionItem{}}
	err := r.db.GetContext(ctx, &o, `SELECT
 (SELECT COUNT(*) FROM businesses WHERE NOT deleted) AS businesses,
 (SELECT COUNT(*) FROM businesses WHERE NOT deleted AND created_at >= date_trunc('month', (NOW() AT TIME ZONE 'UTC'))) AS new_businesses_month,
 (SELECT COUNT(*) FROM businesses WHERE NOT deleted AND status='suspended') AS suspended_businesses,
 (SELECT COUNT(*) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id WHERE NOT b.deleted AND s.status='active') AS active_subscriptions,
 (SELECT COUNT(*) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id WHERE NOT b.deleted AND s.status='past_due') AS past_due,
 (SELECT COUNT(*) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id WHERE NOT b.deleted AND s.status='cancelled') AS cancelled,
 (SELECT COUNT(*) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id WHERE NOT b.deleted AND s.status='trialing') AS trialing,
 (SELECT COUNT(*) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id WHERE NOT b.deleted AND s.status='inactive') AS inactive,
 (SELECT COALESCE(SUM(p.monthly_price),0) FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id
   JOIN platform_plans p ON p.id=s.plan_id WHERE NOT b.deleted AND s.status='active' AND s.auto_renew_revoked_at IS NULL) AS mrr,
 (SELECT COALESCE(SUM(amount),0) FROM platform_invoices WHERE status='paid' AND paid_at >= date_trunc('month', NOW() AT TIME ZONE 'UTC')) AS revenue_month,
 (SELECT COALESCE(SUM(amount),0) FROM platform_invoices WHERE status='pending') AS outstanding,
 (SELECT COUNT(*) FROM platform_autopay_charges WHERE status='failed' AND updated_at >= date_trunc('month', NOW() AT TIME ZONE 'UTC')) AS failed_autopay_month`)
	if err != nil {
		return nil, fmt.Errorf("platform overview: %w", err)
	}
	if err = r.db.SelectContext(ctx, &o.Series, `WITH months AS (
 SELECT generate_series(date_trunc('month', NOW() AT TIME ZONE 'UTC') - INTERVAL '11 months',
   date_trunc('month', NOW() AT TIME ZONE 'UTC'), INTERVAL '1 month') AS month
)
SELECT to_char(m.month,'YYYY-MM') AS month,
 COALESCE((SELECT SUM(amount) FROM platform_invoices i WHERE i.status='paid' AND i.paid_at >= m.month AND i.paid_at < m.month + INTERVAL '1 month'),0) AS revenue,
 (SELECT COUNT(*) FROM businesses b WHERE NOT b.deleted AND b.created_at >= m.month AND b.created_at < m.month + INTERVAL '1 month') AS new_businesses
FROM months m ORDER BY m.month`); err != nil {
		return nil, fmt.Errorf("platform overview series: %w", err)
	}
	if err = r.db.SelectContext(ctx, &o.Attention, `SELECT * FROM (
 SELECT 'past_due' AS kind, b.id AS business_id, b.name AS business_name, b.id::text AS entity_id,
   'Langganan menunggak sejak ' || to_char(COALESCE(s.paid_through, s.updated_at),'DD-MM-YYYY') AS detail, s.updated_at AS at,
   NULL::text AS code
 FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id
 WHERE NOT b.deleted AND s.status='past_due'
 UNION ALL
 SELECT 'charge_review', b.id, b.name, ac.id::text, 'Autopay perlu ditinjau', ac.updated_at, ac.failure_code
 FROM platform_autopay_charges ac JOIN platform_invoices i ON i.id=ac.invoice_id JOIN businesses b ON b.id=i.business_id
 WHERE ac.status='review_required'
 UNION ALL
 SELECT 'checkout_failed', b.id, b.name, cs.id::text, 'Pembayaran checkout perlu ditinjau', cs.updated_at, cs.last_error
 FROM platform_checkout_sessions cs JOIN platform_invoices i ON i.id=cs.invoice_id JOIN businesses b ON b.id=i.business_id
 WHERE cs.status='review_required'
 UNION ALL
 SELECT 'checkout_failed', b.id, b.name, cs.id::text, 'Checkout gagal dibuat', cs.updated_at, cs.last_error
 FROM platform_checkout_sessions cs JOIN platform_invoices i ON i.id=cs.invoice_id JOIN businesses b ON b.id=i.business_id
 WHERE (cs.status='failed' AND cs.updated_at >= (NOW() AT TIME ZONE 'UTC') - INTERVAL '7 days')
    OR (cs.status='creating' AND cs.created_at < (NOW() AT TIME ZONE 'UTC') - INTERVAL '15 minutes')
 UNION ALL
 SELECT 'invoice_stuck', b.id, b.name, i.id::text, 'Tagihan periode ' || to_char(i.period_start,'DD-MM-YYYY') || ' belum lunas dan periodenya sudah lewat', i.period_end,
   NULL::text
 FROM platform_invoices i JOIN businesses b ON b.id=i.business_id
 WHERE NOT b.deleted AND i.status='pending' AND i.period_end <= (NOW() AT TIME ZONE 'UTC')
) x ORDER BY at DESC LIMIT 20`); err != nil {
		return nil, fmt.Errorf("platform overview attention: %w", err)
	}
	for i := range o.Attention {
		if label := failureLabelPtr(o.Attention[i].Code); label != nil {
			o.Attention[i].Detail += ": " + *label
		}
	}
	return &o, nil
}

const businessColumns = `b.id, b.name, b.status, b.created_at, b.suspended_at,
 owner.name AS owner_name, owner.email AS owner_email,
 COALESCE(ps.status,'not_subscribed') AS platform_status, ps.paid_through,
 (SELECT COUNT(*) FROM customers c WHERE c.business_id=b.id AND c.archived_at IS NULL) AS customers,
 (SELECT COUNT(*) FROM subscriptions s JOIN customers c ON c.id=s.customer_id
   WHERE c.business_id=b.id AND s.status IN ('active','trial')) AS active_subscriptions,
 (SELECT COALESCE(SUM(p.amount),0) FROM payments p JOIN invoices i ON i.id=p.invoice_id
   JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id
   WHERE c.business_id=b.id AND p.status='success' AND p.paid_at >= date_trunc('month', (NOW() AT TIME ZONE 'UTC'))) AS revenue_month`

const businessJoins = ` FROM businesses b
 LEFT JOIN platform_subscriptions ps ON ps.business_id=b.id
 LEFT JOIN LATERAL (SELECT u.name, u.email FROM users u WHERE u.business_id=b.id AND u.role='admin'
   ORDER BY u.created_at, u.id LIMIT 1) owner ON TRUE`

func (r *Repository) ListBusinesses(ctx context.Context, f BusinessFilter) ([]BusinessRow, int, error) {
	where := []string{"NOT b.deleted"}
	args := []interface{}{}
	add := func(cond string, value interface{}) {
		args = append(args, value)
		where = append(where, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Search != "" {
		args = append(args, "%"+escapeLike(f.Search)+"%", strings.ToLower(f.Search))
		where = append(where, fmt.Sprintf("(b.name ILIKE $%d OR owner.email ILIKE $%d OR b.id::text = $%d)",
			len(args)-1, len(args)-1, len(args)))
	}
	if f.Status != "" {
		add(`b.status = ?`, f.Status)
	}
	if f.PlatformStatus != "" {
		add(`COALESCE(ps.status,'not_subscribed') = ?`, f.PlatformStatus)
	}
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	query := `SELECT ` + businessColumns + `, COUNT(*) OVER() AS total` + businessJoins +
		` WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(` ORDER BY b.created_at DESC, b.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows := []BusinessRow{}
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, fmt.Errorf("list businesses: %w", err)
	}
	total := 0
	if len(rows) > 0 {
		total = rows[0].Total
	}
	return rows, total, nil
}

func (r *Repository) Business(ctx context.Context, id string) (*BusinessDetail, error) {
	var d BusinessDetail
	err := r.db.GetContext(ctx, &d, `SELECT `+businessColumns+`, 0 AS total,
 b.suspended_reason, COALESCE(NULLIF(b.meta->>'timezone',''),'Asia/Makassar') AS timezone,
 (SELECT COUNT(*) FROM users u WHERE u.business_id=b.id AND u.deactivated_at IS NULL) AS users,
 (SELECT COALESCE(SUM(i.amount),0) FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id
   JOIN customers c ON c.id=s.customer_id WHERE c.business_id=b.id AND i.status='pending') AS outstanding,
 g.provider AS gateway_provider, g.environment AS gateway_environment, g.verified_at AS gateway_verified_at,
 (SELECT COUNT(*) FROM merchant_embed_sites m WHERE m.business_id=b.id AND m.revoked_at IS NULL) AS embed_sites,
 ps.next_billing_date, (ps.status IN ('active','past_due') AND ps.auto_renew_revoked_at IS NULL) IS TRUE AS auto_renew,
 (ps.status IN ('active','past_due') AND ps.auto_renew_revoked_at IS NULL AND ps.payment_token_id IS NOT NULL
   AND ps.auto_renew_consent_at IS NOT NULL AND ps.auto_renew_consent_expires_at > (NOW() AT TIME ZONE 'UTC')) IS TRUE AS auto_debit`+
		businessJoins+` LEFT JOIN business_payment_gateways g ON g.business_id=b.id
 WHERE b.id=$1 AND NOT b.deleted`, id)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) BusinessUsers(ctx context.Context, businessID string) ([]TeamMember, error) {
	rows := []TeamMember{}
	err := r.db.SelectContext(ctx, &rows, `SELECT id, name, email, role, created_at, deactivated_at
 FROM users WHERE business_id=$1 ORDER BY deactivated_at IS NOT NULL, created_at, id`, businessID)
	return rows, err
}

func (r *Repository) BusinessPayments(ctx context.Context, businessID string, page, limit int) ([]Payment, int, error) {
	rows := []Payment{}
	err := r.db.SelectContext(ctx, &rows, `SELECT p.id, p.invoice_id, i.invoice_number, c.name AS customer_name,
 p.provider, p.amount, p.status, p.paid_at, p.created_at, COUNT(*) OVER() AS total
 FROM payments p JOIN invoices i ON i.id=p.invoice_id JOIN subscriptions s ON s.id=i.subscription_id
 JOIN customers c ON c.id=s.customer_id WHERE c.business_id=$1
 ORDER BY p.created_at DESC, p.id DESC LIMIT $2 OFFSET $3`, businessID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	return rows, totalOf(len(rows), func() int { return rows[0].Total }), nil
}

const platformInvoiceColumns = `i.id, i.business_id, b.name AS business_name, i.period_start, i.period_end, i.amount, i.status,
 (i.status='pending' AND i.due_date < (NOW() AT TIME ZONE 'UTC')) AS overdue,
 i.due_date, i.paid_at, i.created_at,
 (SELECT ac.status FROM platform_autopay_charges ac WHERE ac.invoice_id=i.id) AS charge_status,
 EXISTS (SELECT 1 FROM platform_checkout_sessions cs WHERE cs.invoice_id=i.id AND cs.status IN ('creating','active')) AS checkout_pending`

// PlatformInvoices lists platform invoices; businessID and status are optional.
// status is pending, paid or overdue.
func (r *Repository) PlatformInvoices(ctx context.Context, businessID, status string, page, limit int) ([]PlatformInvoice, int, error) {
	where := []string{"TRUE"}
	args := []interface{}{}
	if businessID != "" {
		args = append(args, businessID)
		where = append(where, fmt.Sprintf("i.business_id=$%d", len(args)))
	}
	switch status {
	case "pending", "paid":
		args = append(args, status)
		where = append(where, fmt.Sprintf("i.status=$%d", len(args)))
	case "overdue":
		where = append(where, "i.status='pending' AND i.due_date < (NOW() AT TIME ZONE 'UTC')")
	}
	args = append(args, limit, (page-1)*limit)
	rows := []PlatformInvoice{}
	err := r.db.SelectContext(ctx, &rows, `SELECT `+platformInvoiceColumns+`, COUNT(*) OVER() AS total
 FROM platform_invoices i JOIN businesses b ON b.id=i.business_id
 WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(`
 ORDER BY i.created_at DESC, i.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list platform invoices: %w", err)
	}
	return rows, totalOf(len(rows), func() int { return rows[0].Total }), nil
}

// Charges lists autopay charges (kind "autopay") or checkout sessions (kind
// "checkout"). status filters on the row's own status.
func (r *Repository) Charges(ctx context.Context, kind, status string, page, limit int) ([]Charge, int, error) {
	table, failure := "platform_autopay_charges", "c.failure_code"
	if kind == "checkout" {
		table, failure = "platform_checkout_sessions", "c.last_error"
	}
	args := []interface{}{}
	where := "TRUE"
	if status != "" {
		args = append(args, status)
		where = "c.status=$1"
	}
	args = append(args, limit, (page-1)*limit)
	rows := []Charge{}
	err := r.db.SelectContext(ctx, &rows, fmt.Sprintf(`SELECT c.id, c.invoice_id, i.business_id, b.name AS business_name,
 '%s' AS kind, c.reference_id, c.status, %s AS failure_code, i.amount, i.period_start, c.created_at, c.updated_at,
 COUNT(*) OVER() AS total
 FROM %s c JOIN platform_invoices i ON i.id=c.invoice_id JOIN businesses b ON b.id=i.business_id
 WHERE %s ORDER BY c.created_at DESC, c.id DESC LIMIT $%d OFFSET $%d`,
		kindName(kind), failure, table, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list platform charges: %w", err)
	}
	for i := range rows {
		rows[i].FailureLabel = failureLabelPtr(rows[i].FailureCode)
	}
	return rows, totalOf(len(rows), func() int { return rows[0].Total }), nil
}

func kindName(kind string) string {
	if kind == "checkout" {
		return "checkout"
	}
	return "autopay"
}

func (r *Repository) Health(ctx context.Context) (*Health, error) {
	h := &Health{WebhookFailures: []BusinessCount{}, EmailFailures: []BusinessCount{}, WithoutGateway: []BusinessCount{}, StuckInvoices: []PlatformInvoice{}}
	if err := r.db.SelectContext(ctx, &h.WebhookFailures, `SELECT b.id AS business_id, b.name AS business_name,
 COUNT(*) AS count, MAX(w.received_at) AS last_at
 FROM business_webhook_logs w JOIN businesses b ON b.id=w.business_id
 WHERE w.status='failed' AND w.received_at >= NOW() - INTERVAL '7 days'
 GROUP BY b.id, b.name ORDER BY count DESC, b.name LIMIT 20`); err != nil {
		return nil, fmt.Errorf("health webhooks: %w", err)
	}
	if err := r.db.SelectContext(ctx, &h.EmailFailures, `SELECT b.id AS business_id, b.name AS business_name,
 COUNT(*) AS count, MAX(e.created_at) AS last_at FROM (
   SELECT business_id, created_at FROM email_deliveries WHERE status='failed' AND created_at >= NOW() - INTERVAL '7 days'
 ) e JOIN businesses b ON b.id=e.business_id
 GROUP BY b.id, b.name ORDER BY count DESC, b.name LIMIT 20`); err != nil {
		return nil, fmt.Errorf("health emails: %w", err)
	}
	if err := r.db.SelectContext(ctx, &h.WithoutGateway, `SELECT b.id AS business_id, b.name AS business_name,
 (SELECT COUNT(*) FROM customers c WHERE c.business_id=b.id AND c.archived_at IS NULL) AS count, NULL::timestamptz AS last_at
 FROM businesses b WHERE NOT b.deleted AND b.status='active'
 AND NOT EXISTS (SELECT 1 FROM business_payment_gateways g WHERE g.business_id=b.id)
 ORDER BY count DESC, b.name LIMIT 20`); err != nil {
		return nil, fmt.Errorf("health gateways: %w", err)
	}
	if err := r.db.SelectContext(ctx, &h.StuckInvoices, `SELECT `+platformInvoiceColumns+`, 0 AS total
 FROM platform_invoices i JOIN businesses b ON b.id=i.business_id
 WHERE NOT b.deleted AND i.status='pending' AND i.period_end <= (NOW() AT TIME ZONE 'UTC')
 ORDER BY i.period_end, i.id LIMIT 20`); err != nil {
		return nil, fmt.Errorf("health stuck invoices: %w", err)
	}
	if err := r.db.GetContext(ctx, h, `SELECT
 (SELECT COUNT(*) FROM platform_autopay_charges WHERE status='review_required') AS review_charges,
 (SELECT COUNT(*) FROM platform_checkout_sessions WHERE status='review_required' OR (status='creating' AND created_at < (NOW() AT TIME ZONE 'UTC') - INTERVAL '15 minutes')) AS stuck_checkouts,
 (SELECT COUNT(*) FROM business_webhook_logs WHERE status='failed' AND received_at >= NOW() - INTERVAL '7 days') AS webhook_failures_7d,
 (SELECT COUNT(*) FROM email_deliveries WHERE status='failed' AND created_at >= NOW() - INTERVAL '7 days') AS email_failures_7d`); err != nil {
		return nil, fmt.Errorf("health counts: %w", err)
	}
	return h, nil
}

func (r *Repository) Activity(ctx context.Context, businessID string, page, limit int) ([]ActivityEntry, int, error) {
	args := []interface{}{}
	where := "TRUE"
	if businessID != "" {
		args = append(args, businessID)
		where = "a.business_id=$1"
	}
	args = append(args, limit, (page-1)*limit)
	rows := []ActivityEntry{}
	err := r.db.SelectContext(ctx, &rows, fmt.Sprintf(`SELECT a.id, a.action, a.entity_type, a.entity_id, a.old_value, a.new_value,
 a.created_at, a.actor_id, u.name AS actor_name, u.email AS actor_email, a.business_id, b.name AS business_name,
 COUNT(*) OVER() AS total
 FROM platform_audit_logs a LEFT JOIN users u ON u.id=a.actor_id LEFT JOIN businesses b ON b.id=a.business_id
 WHERE %s ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list platform activity: %w", err)
	}
	return rows, totalOf(len(rows), func() int { return rows[0].Total }), nil
}

func (r *Repository) Team(ctx context.Context) ([]TeamMember, error) {
	rows := []TeamMember{}
	err := r.db.SelectContext(ctx, &rows, `SELECT id, name, email, role, created_at, deactivated_at
 FROM users WHERE business_id IS NULL AND role='super_admin' ORDER BY deactivated_at IS NOT NULL, created_at, id`)
	return rows, err
}

func totalOf(n int, first func() int) int {
	if n == 0 {
		return 0
	}
	return first()
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// TrendSeries returns platform revenue and new-business counts bucketed by
// granularity ("day"|"week"|"month") over [start, end) in UTC. Missing buckets
// are not returned; the frontend fills the gaps. Pool TimeZone is UTC, so the
// naive UTC time columns truncate to the right UTC bucket.
func (r *Repository) TrendSeries(ctx context.Context, start, end time.Time, granularity string) ([]PlatformTrendPoint, error) {
	const query = `WITH events AS (
 SELECT paid_at AS occurred_at, amount AS revenue, 0 AS new_businesses
   FROM platform_invoices WHERE status='paid' AND paid_at IS NOT NULL
 UNION ALL
 SELECT created_at, 0, 1 FROM businesses WHERE NOT deleted
 )
 SELECT TO_CHAR(date_trunc($3, occurred_at),'YYYY-MM-DD') AS date,
   COALESCE(SUM(revenue),0) AS revenue, COALESCE(SUM(new_businesses),0) AS new_businesses
 FROM events WHERE occurred_at >= $1 AND occurred_at < $2 GROUP BY 1 ORDER BY 1`
	rows := []PlatformTrendPoint{}
	err := r.db.SelectContext(ctx, &rows, query, start.UTC(), end.UTC(), granularity)
	if err != nil {
		return nil, fmt.Errorf("platform trend series: %w", err)
	}
	return rows, nil
}
