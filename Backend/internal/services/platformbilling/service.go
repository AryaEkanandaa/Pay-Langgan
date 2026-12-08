package platformbilling

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	billing "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"

	"github.com/jmoiron/sqlx"
)

// MonthlyPrice is the price of the default plan seeded by migration 79. The
// price charged comes from platform_plans; this constant is for tests.
const MonthlyPrice int64 = 300000

type Provider interface {
	CreatePlatformComponentsSession(context.Context, provider.PlatformComponentsRequest) (*provider.XenditSessionResponse, error)
	GetCardSession(context.Context, string, string) (*provider.XenditSessionResponse, error)
	GetHostedSession(context.Context, string) (*provider.XenditSessionResponse, error)
	CancelHostedSession(context.Context, string, string) (*provider.XenditSessionResponse, error)
	CreateRecurringCharge(context.Context, provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error)
	GetRecurringCharge(context.Context, string) (*provider.RecurringChargeResponse, error)
	VerifyCallbackToken(string) bool
}

type Service struct {
	db        *database.DB
	provider  Provider
	publicURL string
	returnURL string
	simulate  bool
}

func NewService(db *database.DB, p Provider, publicURL, returnURL string) (*Service, error) {
	publicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	returnURL = strings.TrimRight(strings.TrimSpace(returnURL), "/")
	if db == nil || p == nil || !strings.HasPrefix(returnURL, "https://") {
		return nil, fmt.Errorf("platform billing requires a database, provider, and HTTPS return URL")
	}
	return &Service{db: db, provider: p, publicURL: publicURL, returnURL: returnURL}, nil
}

// Plan is the PayLanggan plan as a business admin sees it.
type Plan struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Amount       int64  `json:"amount"`
	Currency     string `json:"currency"`
	BillingCycle string `json:"billing_cycle"`
	TrialDays    int    `json:"trial_days"`
	// ConsentAmount is what a new auto-debit consent covers: the scheduled
	// price when it is higher than the current one.
	ConsentAmount           int64      `json:"auto_renew_consent_amount"`
	ConsentText             string     `json:"auto_renew_consent_text"`
	PendingPrice            *int64     `json:"pending_price"`
	PendingPriceEffectiveAt *time.Time `json:"pending_price_effective_at"`
}

// ConsentVersion names the wording of ConsentText. Change both together so
// every recorded consent points at the text the admin agreed to.
const ConsentVersion = "v2"

// ErrRenewalPeriodEnded means the paid period is over, so auto-renewal cannot
// simply be switched back on: the business has to pay for a new period.
var ErrRenewalPeriodEnded = errors.New("Periode langganan sudah berakhir. Lakukan pembayaran baru untuk berlangganan lagi.")

// ErrNoSavedPaymentMethod means there is no card to debit next month.
var ErrNoSavedPaymentMethod = errors.New("Metode pembayaran tersimpan tidak ditemukan. Lakukan pembayaran baru setelah periode berakhir.")

// ErrRenewalNotCancelled means auto-renewal is already on (or never started).
var ErrRenewalNotCancelled = errors.New("Perpanjangan otomatis tidak sedang dihentikan.")

// RenewalConflict reports the 409 errors of ResumeRenewal, whose messages are
// meant for the admin.
func RenewalConflict(err error) bool {
	return errors.Is(err, ErrRenewalPeriodEnded) || errors.Is(err, ErrNoSavedPaymentMethod) || errors.Is(err, ErrRenewalNotCancelled) ||
		errors.Is(err, ErrNoAutoRenew)
}

// CurrentPlan is the plan of a business (the default plan before it has one).
func (s *Service) CurrentPlan(ctx context.Context, businessID string) (*Plan, error) {
	plan, err := SubscriptionPlan(ctx, s.db, businessID)
	if err != nil {
		return nil, err
	}
	return planView(plan, time.Now().UTC()), nil
}

func planView(plan *PlatformPlan, now time.Time) *Plan {
	consent := plan.UpcomingPrice()
	return &Plan{Code: plan.Code, Name: plan.Name, Amount: plan.PriceAt(now), Currency: "IDR", BillingCycle: "monthly",
		TrialDays: plan.TrialDays, ConsentAmount: consent, ConsentText: ConsentText(consent),
		PendingPrice: plan.PendingPrice, PendingPriceEffectiveAt: plan.PendingPriceEffectiveAt}
}

type Invoice struct {
	ID          string     `db:"id" json:"id"`
	BusinessID  string     `db:"business_id" json:"-"`
	Amount      int64      `db:"amount" json:"amount"`
	Status      string     `db:"status" json:"status"`
	PeriodStart time.Time  `db:"period_start" json:"period_start"`
	PeriodEnd   time.Time  `db:"period_end" json:"period_end"`
	DueDate     time.Time  `db:"due_date" json:"due_date"`
	PaidAt      *time.Time `db:"paid_at" json:"paid_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
}

type Subscription struct {
	BusinessID           string     `db:"business_id" json:"business_id"`
	Status               string     `db:"status" json:"status"`
	PaidThrough          *time.Time `db:"paid_through" json:"paid_through"`
	NextBillingDate      *time.Time `db:"next_billing_date" json:"next_billing_date"`
	AutoRenew            bool       `json:"auto_renew"`
	ConsentAt            *time.Time `db:"auto_renew_consent_at" json:"consent_at"`
	PendingInvoice       *Invoice   `json:"pending_invoice,omitempty"`
	CheckoutAvailable    bool       `json:"checkout_available"`
	LegacyCheckoutActive bool       `json:"legacy_checkout_active"`
	// CanResumeRenewal: auto-renewal was cancelled, the paid period is still
	// running and the saved card is still there.
	CanResumeRenewal bool       `json:"can_resume_renewal"`
	TrialEndsAt      *time.Time `db:"trial_ends_at" json:"trial_ends_at"`
	GraceEndsAt      *time.Time `db:"grace_ends_at" json:"grace_ends_at"`
	InactiveAt       *time.Time `db:"inactive_at" json:"inactive_at"`
	ConsentedAmount  *int64     `db:"consented_amount" json:"consented_amount"`
	// NeedsReconsent: auto-debit is on, but a scheduled or current price is
	// higher than what the admin agreed to. Such invoices are paid manually.
	NeedsReconsent bool  `json:"needs_reconsent"`
	Plan           *Plan `json:"plan"`
}

func (s *Service) Status(ctx context.Context, businessID string) (*Subscription, error) {
	var sub Subscription
	plan, err := s.CurrentPlan(ctx, businessID)
	if err != nil {
		return nil, err
	}
	err = s.db.GetContext(ctx, &sub, `SELECT business_id,status,paid_through,next_billing_date,auto_renew_consent_at,
 trial_ends_at,grace_ends_at,inactive_at,consented_amount FROM platform_subscriptions WHERE business_id=$1`, businessID)
	if err == sql.ErrNoRows {
		return &Subscription{BusinessID: businessID, Status: "not_subscribed", Plan: plan}, nil
	}
	if err != nil {
		return nil, err
	}
	sub.Plan = plan
	var revoked *time.Time
	if err := s.db.GetContext(ctx, &revoked, `SELECT auto_renew_revoked_at FROM platform_subscriptions WHERE business_id=$1`, businessID); err != nil {
		return nil, err
	}
	var token *string
	if err := s.db.GetContext(ctx, &token, `SELECT payment_token_id FROM platform_subscriptions WHERE business_id=$1`, businessID); err != nil {
		return nil, err
	}
	sub.AutoRenew = sub.ConsentAt != nil && revoked == nil && token != nil && *token != ""
	sub.NeedsReconsent = sub.AutoRenew && (sub.ConsentedAmount == nil || *sub.ConsentedAmount < plan.ConsentAmount)
	sub.CanResumeRenewal = sub.Status == "cancelled" && sub.PaidThrough != nil && sub.PaidThrough.After(time.Now().UTC()) &&
		token != nil && *token != ""
	var inv Invoice
	err = s.db.GetContext(ctx, &inv, `SELECT id,business_id,amount,status,period_start,period_end,due_date,paid_at,created_at
 FROM platform_invoices WHERE business_id=$1 AND status='pending' ORDER BY created_at DESC, id DESC LIMIT 1`, businessID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		sub.PendingInvoice = &inv
		var link *string
		if err := s.db.GetContext(ctx, &link, `SELECT payment_link_url FROM platform_checkout_sessions
 WHERE invoice_id=$1 AND status='active' ORDER BY created_at DESC, id DESC LIMIT 1`, inv.ID); err == nil {
			sub.CheckoutAvailable = link == nil
			sub.LegacyCheckoutActive = link != nil
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return &sub, nil
}

func (s *Service) Invoices(ctx context.Context, businessID string) ([]Invoice, error) {
	items := []Invoice{}
	err := s.db.SelectContext(ctx, &items, `SELECT id,business_id,amount,status,period_start,period_end,due_date,paid_at,created_at
 FROM platform_invoices WHERE business_id=$1 ORDER BY created_at DESC, id DESC LIMIT 100`, businessID)
	return items, err
}

type Checkout struct {
	InvoiceID        string `json:"invoice_id"`
	Amount           int64  `json:"amount"`
	PaymentSessionID string `json:"payment_session_id"`
	Mode             string `json:"mode"`
	ComponentsSDKKey string `json:"components_sdk_key"`
	Status           string `json:"status"`
	// Simulated is true when the dashboard may finish this checkout with
	// SimulatePayment (mock Xendit, never in production).
	Simulated bool `json:"simulated,omitempty"`
}

func (s *Service) Resume(ctx context.Context, businessID string) (*Checkout, error) {
	var row struct {
		InvoiceID   string `db:"invoice_id"`
		Amount      int64  `db:"amount"`
		SessionID   string `db:"provider_session_id"`
		ReferenceID string `db:"reference_id"`
	}
	err := s.db.GetContext(ctx, &row, `SELECT cs.invoice_id,i.amount,cs.provider_session_id,cs.reference_id
 FROM platform_checkout_sessions cs JOIN platform_invoices i ON i.id=cs.invoice_id
 WHERE i.business_id=$1 AND i.status='pending' AND cs.status='active' AND cs.payment_link_url IS NULL
 AND cs.provider_session_id IS NOT NULL ORDER BY cs.created_at DESC, cs.id DESC LIMIT 1`, businessID)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: tidak ada checkout aktif", utils.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	session, err := s.provider.GetCardSession(ctx, row.SessionID, row.ReferenceID)
	if err != nil {
		return nil, err
	}
	if session.Amount != row.Amount || session.Currency != "IDR" || !sessionReady(session) {
		return nil, fmt.Errorf("%w: checkout sedang menunggu konfirmasi atau sudah kedaluwarsa", utils.ErrConflict)
	}
	return &Checkout{InvoiceID: row.InvoiceID, Amount: row.Amount, PaymentSessionID: session.PaymentSessionID,
		Mode: "COMPONENTS", ComponentsSDKKey: session.ComponentsSDKKey, Status: "active"}, nil
}

func sessionReady(session *provider.XenditSessionResponse) bool {
	return session != nil && session.Mode == "COMPONENTS" && session.Status == "ACTIVE" &&
		session.PaymentSessionID != "" && session.ComponentsSDKKey != "" && session.ExpiresAt.After(time.Now())
}

func (s *Service) Start(ctx context.Context, businessID string, userID string, consent bool) (*Checkout, error) {
	if businessID == "" || !utils.IsID(userID) || !consent {
		return nil, fmt.Errorf("%w: persetujuan debit otomatis bulanan wajib diberikan", utils.ErrBadRequest)
	}
	parsedPublicURL, err := url.Parse(s.publicURL)
	parsedReturnURL, returnErr := url.Parse(s.returnURL)
	if err != nil || parsedPublicURL.Scheme != "https" || parsedPublicURL.Host == "" || parsedPublicURL.Path != "" || parsedPublicURL.RawQuery != "" || parsedPublicURL.Fragment != "" ||
		returnErr != nil || parsedReturnURL.Scheme != "https" || parsedReturnURL.Host != parsedPublicURL.Host || parsedReturnURL.Path != "" || parsedReturnURL.RawQuery != "" || parsedReturnURL.Fragment != "" {
		return nil, fmt.Errorf("%w: APP_PUBLIC_URL and XENDIT_RETURN_BASE_URL must use the same HTTPS frontend origin", utils.ErrBadRequest)
	}
	var payer struct {
		Name  string `db:"name"`
		Email string `db:"email"`
	}
	// A deactivated admin keeps a token until it expires or is checked, so
	// this is checked here too, as is a deleted business.
	if err := s.db.GetContext(ctx, &payer, `SELECT u.name,u.email FROM users u JOIN businesses b ON b.id=u.business_id
 WHERE u.id=$1 AND u.business_id=$2 AND u.role='admin' AND u.deactivated_at IS NULL AND NOT b.deleted`, userID, businessID); err != nil {
		return nil, fmt.Errorf("%w: admin bisnis tidak ditemukan", utils.ErrUnauthorized)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO platform_subscriptions(business_id,plan_id)
 VALUES($1,(SELECT id FROM platform_plans WHERE is_default)) ON CONFLICT DO NOTHING`, businessID); err != nil {
		return nil, err
	}
	var sub struct {
		Status      string     `db:"status"`
		PaidThrough *time.Time `db:"paid_through"`
		TrialEndsAt *time.Time `db:"trial_ends_at"`
	}
	if err = tx.GetContext(ctx, &sub, `SELECT status,paid_through,trial_ends_at FROM platform_subscriptions WHERE business_id=$1 FOR UPDATE`, businessID); err != nil {
		return nil, err
	}
	plan, err := SubscriptionPlan(ctx, tx, businessID)
	if err != nil {
		return nil, err
	}
	paidUp := sub.PaidThrough != nil && sub.PaidThrough.After(time.Now().UTC())
	if sub.Status == "cancelled" && paidUp {
		return nil, fmt.Errorf("%w: periode langganan masih berjalan; aktifkan lagi perpanjangan otomatis", utils.ErrConflict)
	}
	if paidUp {
		return nil, fmt.Errorf("%w: langganan PayLanggan ini sudah dibayar", utils.ErrConflict)
	}
	if sub.Status == "cancelled" {
		// The cancelled period is over: this checkout starts a new subscription.
		if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='pending',updated_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id=$1`, businessID); err != nil {
			return nil, err
		}
	}
	var invoice Invoice
	err = tx.GetContext(ctx, &invoice, `SELECT id,business_id,amount,status,period_start,period_end,due_date,paid_at,created_at
 FROM platform_invoices WHERE business_id=$1 AND status='pending' ORDER BY created_at DESC, id DESC LIMIT 1 FOR UPDATE`, businessID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == sql.ErrNoRows {
		now := time.Now().UTC()
		// Paying during the trial buys the first month after the trial, so
		// the remaining trial days are not lost.
		start := now
		if sub.Status == "trialing" && sub.TrialEndsAt != nil && sub.TrialEndsAt.After(now) {
			start = sub.TrialEndsAt.UTC()
		}
		end, err := billing.NextPeriod(start, start, "monthly")
		if err != nil {
			return nil, err
		}
		if err = tx.GetContext(ctx, &invoice, `INSERT INTO platform_invoices(business_id,plan_id,period_start,period_end,amount,due_date)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id,business_id,amount,status,period_start,period_end,due_date,paid_at,created_at`,
			businessID, plan.ID, start, end, plan.PriceAt(start), now); err != nil {
			return nil, err
		}
	} else if invoice.PeriodEnd.Before(time.Now().UTC()) {
		return nil, fmt.Errorf("%w: tagihan lama ini perlu ditinjau operator", utils.ErrConflict)
	}
	var chargeStatus string
	err = tx.GetContext(ctx, &chargeStatus, `SELECT status FROM platform_autopay_charges WHERE invoice_id=$1`, invoice.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil && chargeStatus != "failed" {
		return nil, fmt.Errorf("%w: penagihan otomatis sedang diproses atau perlu ditinjau", utils.ErrConflict)
	}
	var existing string
	err = tx.GetContext(ctx, &existing, `SELECT status FROM platform_checkout_sessions
 WHERE invoice_id=$1 AND status IN ('creating','active') ORDER BY created_at DESC, id DESC LIMIT 1`, invoice.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		return nil, fmt.Errorf("%w: checkout masih aktif; lanjutkan pembayaran atau tunggu konfirmasinya", utils.ErrConflict)
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET auto_renew_consent_at=$2,
 auto_renew_consent_expires_at=$3,auto_renew_revoked_at=NULL,
 consent_reference=$4,consented_amount=$5,updated_at=$2 WHERE business_id=$1`, businessID, now, now.AddDate(1, 0, 0),
		consentReference(userID, now), plan.UpcomingPrice()); err != nil {
		return nil, err
	}
	random := make([]byte, 12)
	if _, err = rand.Read(random); err != nil {
		return nil, err
	}
	reference := "platform_" + hex.EncodeToString(random)
	var checkoutID string
	if err = tx.GetContext(ctx, &checkoutID, `INSERT INTO platform_checkout_sessions(invoice_id,reference_id,status)
 VALUES($1,$2,'creating') RETURNING id`, invoice.ID, reference); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	returnURL := s.returnURL + "/dashboard/tagihan-platform"
	response, err := s.provider.CreatePlatformComponentsSession(ctx, provider.PlatformComponentsRequest{
		ReferenceID: reference, Amount: invoice.Amount, BusinessID: businessID,
		PayerName: payer.Name, PayerEmail: payer.Email,
		Origin: parsedPublicURL.Scheme + "://" + parsedPublicURL.Host, ReturnURL: returnURL,
	})
	if err != nil {
		if provider.SessionCreationRejected(err) {
			_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_checkout_sessions SET status='failed',last_error='provider_rejected',updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, checkoutID)
		}
		return nil, fmt.Errorf("create platform Xendit components checkout: %w", err)
	}
	if response.Amount != invoice.Amount || response.Currency != "IDR" || response.ReferenceID != reference || !sessionReady(response) {
		return nil, fmt.Errorf("Xendit returned an incomplete platform components checkout")
	}
	activated, err := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE platform_checkout_sessions
	 SET provider_session_id=$2,status='active',updated_at=(NOW() AT TIME ZONE 'UTC')
	 WHERE id=$1 AND status='creating'`, checkoutID, response.PaymentSessionID)
	if err != nil {
		return nil, err
	}
	// The worker closes sessions stuck in "creating" (or a webhook already
	// settled it): do not hand the payer a session the database gave up on.
	if rows, err := activated.RowsAffected(); err != nil {
		return nil, err
	} else if rows != 1 {
		return nil, fmt.Errorf("%w: checkout terlalu lama dimulai; silakan coba lagi", utils.ErrConflict)
	}
	return &Checkout{InvoiceID: invoice.ID, Amount: invoice.Amount, PaymentSessionID: response.PaymentSessionID,
		Mode: "COMPONENTS", ComponentsSDKKey: response.ComponentsSDKKey, Status: "active"}, nil
}

// Cancel stops auto-renewal. userID is the admin who did it; it is recorded
// in the business's activity log.
func (s *Service) Cancel(ctx context.Context, businessID, userID string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var previous string
	err = tx.GetContext(ctx, &previous, `SELECT status FROM platform_subscriptions
 WHERE business_id=$1 AND status IN ('active','past_due') FOR UPDATE`, businessID)
	if err == sql.ErrNoRows {
		return utils.ErrConflict
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='cancelled',auto_renew_revoked_at=(NOW() AT TIME ZONE 'UTC'),
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id=$1`, businessID); err != nil {
		return err
	}
	if err = audit.Record(ctx, tx, audit.Entry(businessID, userID, "cancel_platform_auto_renew", "platform_subscription", "",
		models.JSONMap{"status": previous}, models.JSONMap{"status": "cancelled"})); err != nil {
		return err
	}
	return tx.Commit()
}

func consentReference(userID string, at time.Time) string {
	return fmt.Sprintf("checkbox:%s:user:%s:%d", ConsentVersion, userID, at.UnixNano())
}

// ResumeRenewal turns auto-renewal back on after Cancel, while the paid period
// is still running. Like Start, it needs fresh consent from an admin, which is
// recorded on the subscription and in the audit log.
func (s *Service) ResumeRenewal(ctx context.Context, businessID, userID string, consent bool) (*Subscription, error) {
	if businessID == "" || !utils.IsID(userID) || !consent {
		return nil, fmt.Errorf("%w: persetujuan debit otomatis bulanan wajib diberikan", utils.ErrBadRequest)
	}
	var adminID string
	if err := s.db.GetContext(ctx, &adminID, `SELECT id FROM users WHERE id=$1 AND business_id=$2 AND role='admin' AND deactivated_at IS NULL`, userID, businessID); err != nil {
		return nil, fmt.Errorf("%w: admin bisnis tidak ditemukan", utils.ErrUnauthorized)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var sub struct {
		Status      string     `db:"status"`
		PaidThrough *time.Time `db:"paid_through"`
		Token       *string    `db:"payment_token_id"`
		RevokedAt   *time.Time `db:"auto_renew_revoked_at"`
	}
	err = tx.GetContext(ctx, &sub, `SELECT status,paid_through,payment_token_id,auto_renew_revoked_at
 FROM platform_subscriptions WHERE business_id=$1 FOR UPDATE`, businessID)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: langganan PayLanggan tidak ditemukan", utils.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if sub.Status != "cancelled" {
		return nil, ErrRenewalNotCancelled
	}
	if sub.PaidThrough == nil || !sub.PaidThrough.After(now) {
		return nil, ErrRenewalPeriodEnded
	}
	if sub.Token == nil || *sub.Token == "" {
		return nil, ErrNoSavedPaymentMethod
	}
	plan, err := SubscriptionPlan(ctx, tx, businessID)
	if err != nil {
		return nil, err
	}
	amount := plan.UpcomingPrice()
	reference := consentReference(userID, now)
	expires := now.AddDate(1, 0, 0)
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status='active',auto_renew_consent_at=$2,
 auto_renew_consent_expires_at=$3,auto_renew_revoked_at=NULL,consent_reference=$4,consented_amount=$5,updated_at=$2
 WHERE business_id=$1`, businessID, now, expires, reference, amount); err != nil {
		return nil, err
	}
	old := models.JSONMap{"status": "cancelled", "paid_through": sub.PaidThrough.Format(time.RFC3339)}
	if sub.RevokedAt != nil {
		old["auto_renew_revoked_at"] = sub.RevokedAt.Format(time.RFC3339)
	}
	if err = audit.Record(ctx, tx, audit.Entry(businessID, userID, "resume_platform_auto_renew", "platform_subscription", "", old, models.JSONMap{
		"status": "active", "consent_at": now.Format(time.RFC3339Nano), "consent_expires_at": expires.Format(time.RFC3339),
		"consent_reference": reference, "consent_version": ConsentVersion, "consent_text": ConsentText(amount),
		"consented_amount": amount,
	})); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.Status(ctx, businessID)
}

// ErrNoAutoRenew means there is no auto-debit consent to renew.
var ErrNoAutoRenew = errors.New("Debit otomatis tidak sedang aktif, jadi tidak perlu persetujuan ulang.")

// Reconsent records an admin's agreement to the plan's new price, so
// auto-debit keeps paying invoices at that price. Without it, invoices above
// the consented amount are left for manual payment.
func (s *Service) Reconsent(ctx context.Context, businessID, userID string, consent bool) (*Subscription, error) {
	if businessID == "" || !utils.IsID(userID) || !consent {
		return nil, fmt.Errorf("%w: persetujuan debit otomatis bulanan wajib diberikan", utils.ErrBadRequest)
	}
	var adminID string
	if err := s.db.GetContext(ctx, &adminID, `SELECT id FROM users WHERE id=$1 AND business_id=$2 AND role='admin' AND deactivated_at IS NULL`, userID, businessID); err != nil {
		return nil, fmt.Errorf("%w: admin bisnis tidak ditemukan", utils.ErrUnauthorized)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var sub struct {
		ConsentAt *time.Time `db:"auto_renew_consent_at"`
		RevokedAt *time.Time `db:"auto_renew_revoked_at"`
		Token     *string    `db:"payment_token_id"`
		Amount    *int64     `db:"consented_amount"`
	}
	err = tx.GetContext(ctx, &sub, `SELECT auto_renew_consent_at,auto_renew_revoked_at,payment_token_id,consented_amount
 FROM platform_subscriptions WHERE business_id=$1 FOR UPDATE`, businessID)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: langganan PayLanggan tidak ditemukan", utils.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	if sub.ConsentAt == nil || sub.RevokedAt != nil || sub.Token == nil || *sub.Token == "" {
		return nil, ErrNoAutoRenew
	}
	plan, err := SubscriptionPlan(ctx, tx, businessID)
	if err != nil {
		return nil, err
	}
	amount := plan.UpcomingPrice()
	now := time.Now().UTC()
	reference := consentReference(userID, now)
	expires := now.AddDate(1, 0, 0)
	if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET auto_renew_consent_at=$2,auto_renew_consent_expires_at=$3,
 consent_reference=$4,consented_amount=$5,updated_at=$2 WHERE business_id=$1`, businessID, now, expires, reference, amount); err != nil {
		return nil, err
	}
	old := models.JSONMap{}
	if sub.Amount != nil {
		old["consented_amount"] = *sub.Amount
	}
	if err = audit.Record(ctx, tx, audit.Entry(businessID, userID, "reconsent_platform_auto_renew", "platform_subscription", "", old, models.JSONMap{
		"consented_amount": amount, "consent_at": now.Format(time.RFC3339Nano), "consent_expires_at": expires.Format(time.RFC3339),
		"consent_reference": reference, "consent_version": ConsentVersion, "consent_text": ConsentText(amount),
	})); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.Status(ctx, businessID)
}

type sessionEvent struct {
	Event string `json:"event"`
	Data  struct {
		PaymentSessionID string `json:"payment_session_id"`
		ReferenceID      string `json:"reference_id"`
		Status           string `json:"status"`
		Currency         string `json:"currency"`
		Amount           int64  `json:"amount"`
		PaymentTokenID   string `json:"payment_token_id"`
		PaymentID        string `json:"payment_id"`
	} `json:"data"`
}

func (s *Service) Webhook(ctx context.Context, callbackToken string, raw []byte) error {
	if !s.provider.VerifyCallbackToken(callbackToken) {
		return utils.ErrUnauthorized
	}
	var event sessionEvent
	if len(raw) > 1<<20 || json.Unmarshal(raw, &event) != nil || event.Data.ReferenceID == "" || event.Data.PaymentSessionID == "" {
		return utils.ErrBadRequest
	}
	if event.Event != "payment_session.completed" && event.Event != "payment_session.expired" {
		return utils.ErrBadRequest
	}
	return s.applySessionEvent(ctx, event)
}

func (s *Service) applySessionEvent(ctx context.Context, event sessionEvent) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var row struct {
		ID            string    `db:"id"`
		InvoiceID     string    `db:"invoice_id"`
		BusinessID    string    `db:"business_id"`
		SessionID     *string   `db:"provider_session_id"`
		Amount        int64     `db:"amount"`
		SessionStatus string    `db:"session_status"`
		InvoiceStatus string    `db:"invoice_status"`
		PeriodStart   time.Time `db:"period_start"`
		PeriodEnd     time.Time `db:"period_end"`
	}
	err = tx.GetContext(ctx, &row, `SELECT cs.id,cs.invoice_id,i.business_id,cs.provider_session_id,i.amount,
 cs.status AS session_status,i.status AS invoice_status,i.period_start,i.period_end
 FROM platform_checkout_sessions cs JOIN platform_invoices i ON i.id=cs.invoice_id
 WHERE cs.reference_id=$1 FOR UPDATE OF cs,i`, event.Data.ReferenceID)
	if err == sql.ErrNoRows {
		return utils.ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.SessionID != nil && *row.SessionID != event.Data.PaymentSessionID {
		return utils.ErrBadRequest
	}
	if event.Data.Currency != "IDR" || event.Data.Amount != row.Amount {
		return utils.ErrBadRequest
	}
	if row.SessionStatus == "completed" || row.SessionStatus == "review_required" {
		return nil
	}
	if event.Event == "payment_session.completed" {
		if event.Data.Status != "COMPLETED" || event.Data.PaymentID == "" {
			return utils.ErrBadRequest
		}
		if row.InvoiceStatus != "pending" {
			// The invoice was already paid another way, so this payment is a
			// second one. Answering with an error would only make Xendit
			// retry; the session is kept for an operator to refund instead.
			if _, err = tx.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='review_required',last_error='duplicate_payment',
 provider_session_id=COALESCE(provider_session_id,$2),updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, row.ID, event.Data.PaymentSessionID); err != nil {
				return err
			}
			if err = audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{BusinessID: row.BusinessID,
				Action: "platform_duplicate_payment", EntityType: "platform_checkout_session", EntityID: row.ID,
				OldValue: models.JSONMap{"status": row.SessionStatus},
				NewValue: models.JSONMap{"status": "review_required", "failure_code": "duplicate_payment", "invoice_id": row.InvoiceID,
					"amount": row.Amount, "payment_id": event.Data.PaymentID, "payment_session_id": event.Data.PaymentSessionID}}); err != nil {
				return err
			}
			return tx.Commit()
		}
		if err = MarkInvoicePaid(ctx, tx, row.BusinessID, row.InvoiceID, row.PeriodStart, row.PeriodEnd); err != nil {
			return err
		}
		if event.Data.PaymentTokenID != "" {
			if _, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET payment_token_id=$2
 WHERE business_id=$1 AND auto_renew_revoked_at IS NULL`, row.BusinessID, event.Data.PaymentTokenID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='completed',provider_session_id=COALESCE(provider_session_id,$2),updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, row.ID, event.Data.PaymentSessionID)
	} else {
		if event.Data.Status != "EXPIRED" {
			return utils.ErrBadRequest
		}
		_, err = tx.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='expired',provider_session_id=COALESCE(provider_session_id,$2),updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1 AND status IN ('creating','active')`, row.ID, event.Data.PaymentSessionID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// MarkInvoicePaid settles a pending platform invoice inside tx: the invoice
// becomes paid and the subscription is paid through the invoice's period end
// (never moved backwards). A trialing, overdue or inactive subscription
// becomes active; a cancelled subscription stays cancelled. Checkout,
// autopay and the Super Admin console all use it, so a paid invoice looks the
// same whichever way it was paid.
func MarkInvoicePaid(ctx context.Context, tx sqlx.ExecerContext, businessID, invoiceID string, periodStart, periodEnd time.Time) error {
	result, err := tx.ExecContext(ctx, `UPDATE platform_invoices SET status='paid',paid_at=(NOW() AT TIME ZONE 'UTC')
 WHERE id=$1 AND business_id=$2 AND status='pending'`, invoiceID, businessID)
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil {
		return err
	} else if rows != 1 {
		return utils.ErrConflict
	}
	// Every SET expression sees the row as it was: an inactive business that
	// pays is recorded as reactivated, so its customers' renewals resume with
	// the current period only (see billing.RenewalService).
	_, err = tx.ExecContext(ctx, `UPDATE platform_subscriptions SET status=CASE WHEN status='cancelled' THEN 'cancelled' ELSE 'active' END,
 reactivated_at=CASE WHEN status='inactive' THEN (NOW() AT TIME ZONE 'UTC') ELSE reactivated_at END,
 grace_ends_at=NULL,inactive_at=NULL,
 billing_anchor=COALESCE(billing_anchor,$2),
 next_billing_date=GREATEST(COALESCE(paid_through,$3),$3),paid_through=GREATEST(COALESCE(paid_through,$3),$3),
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE business_id=$1`, businessID, periodStart, periodEnd)
	return err
}

func isDefinitive(err error) bool {
	var validation *provider.ValidationError
	var api *provider.XenditAPIError
	return errors.As(err, &validation) || (errors.As(err, &api) && (api.StatusCode == 400 || api.StatusCode == 401 || api.StatusCode == 403 || api.StatusCode == 404 || api.StatusCode == 422))
}
