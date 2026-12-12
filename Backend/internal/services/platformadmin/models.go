package platformadmin

import (
	"time"

	"pay-langgan/internal/models"
)

// Overview is the Super Admin home page.
type Overview struct {
	Businesses          int             `db:"businesses" json:"businesses"`
	NewBusinessesMonth  int             `db:"new_businesses_month" json:"new_businesses_this_month"`
	SuspendedBusinesses int             `db:"suspended_businesses" json:"suspended_businesses"`
	ActiveSubscriptions int             `db:"active_subscriptions" json:"active_subscriptions"`
	PastDue             int             `db:"past_due" json:"past_due_subscriptions"`
	Cancelled           int             `db:"cancelled" json:"cancelled_subscriptions"`
	Trialing            int             `db:"trialing" json:"trialing_subscriptions"`
	Inactive            int             `db:"inactive" json:"inactive_subscriptions"`
	MRR                 int64           `db:"mrr" json:"mrr"`
	RevenueThisMonth    int64           `db:"revenue_month" json:"revenue_this_month"`
	OutstandingAmount   int64           `db:"outstanding" json:"outstanding_amount"`
	FailedAutopayMonth  int             `db:"failed_autopay_month" json:"failed_autopay_this_month"`
	Series              []MonthPoint    `json:"series"`
	Attention           []AttentionItem `json:"attention"`
	Generated           time.Time       `json:"generated_at"`
}

// MonthPoint is one calendar month (UTC) of the overview chart.
type MonthPoint struct {
	Month         string `db:"month" json:"month"` // YYYY-MM
	Revenue       int64  `db:"revenue" json:"revenue"`
	NewBusinesses int    `db:"new_businesses" json:"new_businesses"`
}

// AttentionItem is something an operator should look at.
type AttentionItem struct {
	Kind         string    `db:"kind" json:"kind"` // past_due | charge_review | checkout_failed | invoice_stuck
	BusinessID   string    `db:"business_id" json:"business_id"`
	BusinessName string    `db:"business_name" json:"business_name"`
	EntityID     string    `db:"entity_id" json:"entity_id"`
	Detail       string    `db:"detail" json:"detail"`
	At           time.Time `db:"at" json:"at"`
	// Code is the failure code behind a charge_review or checkout_failed
	// item; Overview appends its label to Detail.
	Code *string `db:"code" json:"-"`
}

type BusinessFilter struct {
	Search         string
	Status         string // active | suspended
	PlatformStatus string // not_subscribed | pending | active | past_due | cancelled
	Page           int
	Limit          int
}

type BusinessRow struct {
	ID                  string     `db:"id" json:"id"`
	Name                string     `db:"name" json:"name"`
	Status              string     `db:"status" json:"status"`
	CreatedAt           time.Time  `db:"created_at" json:"created_at"`
	SuspendedAt         *time.Time `db:"suspended_at" json:"suspended_at"`
	OwnerName           *string    `db:"owner_name" json:"owner_name"`
	OwnerEmail          *string    `db:"owner_email" json:"owner_email"`
	PlatformStatus      string     `db:"platform_status" json:"platform_status"`
	PaidThrough         *time.Time `db:"paid_through" json:"paid_through"`
	Customers           int        `db:"customers" json:"customers"`
	ActiveSubscriptions int        `db:"active_subscriptions" json:"active_subscriptions"`
	RevenueThisMonth    float64    `db:"revenue_month" json:"revenue_this_month"`
	Total               int        `db:"total" json:"-"`
}

type BusinessDetail struct {
	BusinessRow
	SuspendedReason   *string    `db:"suspended_reason" json:"suspended_reason"`
	Timezone          string     `db:"timezone" json:"timezone"`
	Users             int        `db:"users" json:"users"`
	OutstandingAmount float64    `db:"outstanding" json:"outstanding_amount"`
	GatewayProvider   *string    `db:"gateway_provider" json:"gateway_provider"`
	GatewayEnv        *string    `db:"gateway_environment" json:"gateway_environment"`
	GatewayVerifiedAt *time.Time `db:"gateway_verified_at" json:"gateway_verified_at"`
	EmbedSites        int        `db:"embed_sites" json:"embed_sites"`
	NextBillingDate   *time.Time `db:"next_billing_date" json:"next_billing_date"`
	AutoRenew         bool       `db:"auto_renew" json:"auto_renew"`
	// AutoDebit is true only when the next invoice will be charged to a saved card:
	// a token, an unexpired consent and no revocation. AutoRenew alone just means
	// a new invoice will be issued.
	AutoDebit bool `db:"auto_debit" json:"auto_debit"`
}

type TeamMember struct {
	ID            string     `db:"id" json:"id"`
	Name          string     `db:"name" json:"name"`
	Email         string     `db:"email" json:"email"`
	Role          string     `db:"role" json:"role"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	DeactivatedAt *time.Time `db:"deactivated_at" json:"deactivated_at"`
}

type Payment struct {
	ID            string     `db:"id" json:"id"`
	InvoiceID     string     `db:"invoice_id" json:"invoice_id"`
	InvoiceNumber string     `db:"invoice_number" json:"invoice_number"`
	CustomerName  string     `db:"customer_name" json:"customer_name"`
	Provider      string     `db:"provider" json:"provider"`
	Amount        float64    `db:"amount" json:"amount"`
	Status        string     `db:"status" json:"status"`
	PaidAt        *time.Time `db:"paid_at" json:"paid_at"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	Total         int        `db:"total" json:"-"`
}

type PlatformInvoice struct {
	ID              string     `db:"id" json:"id"`
	BusinessID      string     `db:"business_id" json:"business_id"`
	BusinessName    string     `db:"business_name" json:"business_name"`
	PeriodStart     time.Time  `db:"period_start" json:"period_start"`
	PeriodEnd       time.Time  `db:"period_end" json:"period_end"`
	Amount          int64      `db:"amount" json:"amount"`
	Status          string     `db:"status" json:"status"`
	Overdue         bool       `db:"overdue" json:"overdue"`
	DueDate         time.Time  `db:"due_date" json:"due_date"`
	PaidAt          *time.Time `db:"paid_at" json:"paid_at"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	ChargeStatus    *string    `db:"charge_status" json:"charge_status"`
	CheckoutPending bool       `db:"checkout_pending" json:"checkout_pending"`
	Total           int        `db:"total" json:"-"`
}

type Charge struct {
	ID           string    `db:"id" json:"id"`
	InvoiceID    string    `db:"invoice_id" json:"invoice_id"`
	BusinessID   string    `db:"business_id" json:"business_id"`
	BusinessName string    `db:"business_name" json:"business_name"`
	Kind         string    `db:"kind" json:"kind"` // autopay | checkout
	ReferenceID  string    `db:"reference_id" json:"reference_id"`
	Status       string    `db:"status" json:"status"`
	FailureCode  *string   `db:"failure_code" json:"failure_code"`
	FailureLabel *string   `db:"-" json:"failure_label"`
	Amount       int64     `db:"amount" json:"amount"`
	PeriodStart  time.Time `db:"period_start" json:"period_start"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
	Total        int       `db:"total" json:"-"`
}

type Health struct {
	WebhookFailures   []BusinessCount   `json:"webhook_failures"`
	EmailFailures     []BusinessCount   `json:"email_failures"`
	WithoutGateway    []BusinessCount   `json:"without_gateway"`
	StuckInvoices     []PlatformInvoice `json:"stuck_invoices"`
	ReviewCharges     int               `db:"review_charges" json:"review_charges"`
	StuckCheckouts    int               `db:"stuck_checkouts" json:"stuck_checkouts"`
	WebhookFailures7d int               `db:"webhook_failures_7d" json:"webhook_failures_7d"`
	EmailFailures7d   int               `db:"email_failures_7d" json:"email_failures_7d"`
}

type BusinessCount struct {
	BusinessID   string     `db:"business_id" json:"business_id"`
	BusinessName string     `db:"business_name" json:"business_name"`
	Count        int        `db:"count" json:"count"`
	LastAt       *time.Time `db:"last_at" json:"last_at"`
}

type ActivityEntry struct {
	ID           string         `db:"id" json:"id"`
	Action       string         `db:"action" json:"action"`
	EntityType   string         `db:"entity_type" json:"entity_type"`
	EntityID     *string        `db:"entity_id" json:"entity_id"`
	OldValue     models.JSONMap `db:"old_value" json:"old_value"`
	NewValue     models.JSONMap `db:"new_value" json:"new_value"`
	CreatedAt    time.Time      `db:"created_at" json:"created_at"`
	ActorID      *string        `db:"actor_id" json:"actor_id"`
	ActorName    *string        `db:"actor_name" json:"actor_name"`
	ActorEmail   *string        `db:"actor_email" json:"actor_email"`
	BusinessID   *string        `db:"business_id" json:"business_id"`
	BusinessName *string        `db:"business_name" json:"business_name"`
	Total        int            `db:"total" json:"-"`
}

// CreatedMember is returned once, with the generated password.
type CreatedMember struct {
	TeamMember
	Password string `json:"password"`
}

// PlatformTrendPoint is one bucket (day, week, or month in UTC) of the
// platform trend charts: revenue booked and businesses that signed up.
type PlatformTrendPoint struct {
	Date          string `db:"date" json:"date"` // YYYY-MM-DD, the bucket's first day
	Revenue       int64  `db:"revenue" json:"revenue"`
	NewBusinesses int    `db:"new_businesses" json:"new_businesses"`
}

// PlatformTrendTotals sums one period of the trend series.
type PlatformTrendTotals struct {
	Revenue       int64 `json:"revenue"`
	NewBusinesses int   `json:"new_businesses"`
}

// PlatformTrendChange is the percentage change from the previous period,
// rounded to one decimal. Nil when the previous value is 0.
type PlatformTrendChange struct {
	Revenue       *float64 `json:"revenue"`
	NewBusinesses *float64 `json:"new_businesses"`
}

// PlatformTrendComparison compares the selected range with the period of the
// same length right before it, in UTC.
type PlatformTrendComparison struct {
	PreviousFrom   string               `json:"previous_from"`
	PreviousTo     string               `json:"previous_to"`
	Current        PlatformTrendTotals  `json:"current"`
	Previous       PlatformTrendTotals  `json:"previous"`
	Change         PlatformTrendChange  `json:"change"`
	PreviousSeries []PlatformTrendPoint `json:"previous_series"`
}

// PlatformTrends is the ranged platform dashboard: the same shape the business
// dashboard uses for range_stats, but counted in UTC and for the platform.
type PlatformTrends struct {
	From        string                   `json:"from"`
	To          string                   `json:"to"`
	Timezone    string                   `json:"timezone"`
	Granularity string                   `json:"granularity"`
	Series      []PlatformTrendPoint     `json:"series"`
	Comparison  *PlatformTrendComparison `json:"comparison,omitempty"`
}
