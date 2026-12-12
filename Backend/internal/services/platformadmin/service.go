// Package platformadmin is the Super Admin console: a read-only view of every
// business and the few things the platform itself owns (business status,
// platform billing and Super Admin accounts). Every change is written to
// platform_audit_logs in the same transaction.
package platformadmin

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/services/platformbilling"
	revenuesvc "pay-langgan/internal/services/revenue"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Messages for the console. They wrap utils errors so handlers can pick the
// status code, and their text is shown to the operator.
var (
	ErrReasonRequired    = fmt.Errorf("%w: Alasan penangguhan wajib diisi (5–500 karakter).", utils.ErrBadRequest)
	ErrAlreadySuspended  = fmt.Errorf("%w: Bisnis ini sudah ditangguhkan.", utils.ErrConflict)
	ErrNotSuspended      = fmt.Errorf("%w: Bisnis ini tidak sedang ditangguhkan.", utils.ErrConflict)
	ErrNoSubscription    = fmt.Errorf("%w: Bisnis ini belum memiliki langganan PayLanggan.", utils.ErrConflict)
	ErrInvoiceNotPending = fmt.Errorf("%w: Tagihan ini tidak sedang menunggu pembayaran.", utils.ErrConflict)
	ErrChargeInFlight    = fmt.Errorf("%w: Autopay untuk tagihan ini sedang diproses. Tunggu hasilnya atau tinjau di halaman Autopay & checkout.", utils.ErrConflict)
	ErrChargeNotReview   = fmt.Errorf("%w: Charge ini tidak sedang menunggu tinjauan.", utils.ErrConflict)
	ErrMonths            = fmt.Errorf("%w: Perpanjangan harus 1–12 bulan.", utils.ErrBadRequest)
	ErrOutcome           = fmt.Errorf("%w: Hasil tinjauan harus berhasil atau gagal.", utils.ErrBadRequest)
	ErrNoteTooLong       = fmt.Errorf("%w: Catatan maksimal 500 karakter.", utils.ErrBadRequest)
	ErrMemberInput       = fmt.Errorf("%w: Nama (2–100 karakter) dan email yang valid wajib diisi.", utils.ErrBadRequest)
	ErrEmailTaken        = fmt.Errorf("%w: Email ini sudah terdaftar.", utils.ErrConflict)
	ErrDeactivateSelf    = fmt.Errorf("%w: Anda tidak bisa menonaktifkan akun Anda sendiri.", utils.ErrConflict)
	ErrLastSuperAdmin    = fmt.Errorf("%w: Super admin aktif terakhir tidak bisa dinonaktifkan.", utils.ErrConflict)
	ErrAlreadyInactive   = fmt.Errorf("%w: Akun ini sudah nonaktif.", utils.ErrConflict)
	ErrCheckoutPaid      = fmt.Errorf("%w: Bisnis ini sudah membayar tagihan ini lewat checkout Xendit. Tunggu konfirmasinya; jangan tandai lunas manual.", utils.ErrConflict)
	ErrCheckoutCancel    = fmt.Errorf("%w: Checkout Xendit untuk tagihan ini masih aktif dan gagal dibatalkan. Coba lagi beberapa saat lagi.", utils.ErrConflict)
	ErrCheckoutStarting  = fmt.Errorf("%w: Bisnis ini sedang membuka checkout untuk tagihan ini. Coba lagi beberapa menit lagi.", utils.ErrConflict)
)

// SessionProvider closes a platform checkout at Xendit before a Super Admin
// marks its invoice paid, so the business cannot pay it a second time.
type SessionProvider interface {
	GetCardSession(ctx context.Context, sessionID, referenceID string) (*provider.XenditSessionResponse, error)
	CancelHostedSession(ctx context.Context, sessionID, referenceID string) (*provider.XenditSessionResponse, error)
}

type Service struct {
	db       *database.DB
	repo     *Repository
	sessions SessionProvider
}

func NewService(db *database.DB, sessions SessionProvider) *Service {
	return &Service{db: db, repo: NewRepository(db), sessions: sessions}
}

func (s *Service) Repo() *Repository { return s.repo }

// Page normalises paging input.
func Page(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	o, err := s.repo.Overview(ctx)
	if err != nil {
		return nil, err
	}
	o.Generated = time.Now().UTC()
	return o, nil
}

func (s *Service) ListBusinesses(ctx context.Context, f BusinessFilter) ([]BusinessRow, int, error) {
	f.Page, f.Limit = Page(f.Page, f.Limit)
	f.Search = strings.TrimSpace(f.Search)
	if f.Status != "" && f.Status != models.BusinessStatusActive && f.Status != models.BusinessStatusSuspended {
		return nil, 0, fmt.Errorf("%w: status bisnis tidak dikenal", utils.ErrBadRequest)
	}
	switch f.PlatformStatus {
	case "", "not_subscribed", "pending", "active", "past_due", "cancelled":
	default:
		return nil, 0, fmt.Errorf("%w: status langganan tidak dikenal", utils.ErrBadRequest)
	}
	return s.repo.ListBusinesses(ctx, f)
}

// Business returns one business, or utils.ErrNotFound.
func (s *Service) Business(ctx context.Context, id string) (*BusinessDetail, error) {
	if !utils.IsID(id) {
		return nil, utils.ErrNotFound
	}
	d, err := s.repo.Business(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrNotFound
	}
	return d, err
}

func cleanNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return "", ErrNoteTooLong
	}
	return note, nil
}

func (s *Service) withTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Suspend blocks a business: its users cannot sign in or use the dashboard,
// its public pages close and no new invoices are issued for it.
func (s *Service) Suspend(ctx context.Context, businessID, reason, actorID string) (*BusinessDetail, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 5 || n > 500 {
		return nil, ErrReasonRequired
	}
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		var current struct {
			Name   string `db:"name"`
			Status string `db:"status"`
		}
		if err := tx.GetContext(ctx, &current, `SELECT name, status FROM businesses WHERE id=$1 AND NOT deleted FOR UPDATE`, businessID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		if current.Status == models.BusinessStatusSuspended {
			return ErrAlreadySuspended
		}
		if _, err := tx.ExecContext(ctx, `UPDATE businesses SET status='suspended', suspended_at=NOW(), suspended_reason=$2,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, businessID, reason); err != nil {
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, BusinessID: businessID,
			Action: "suspend_business", EntityType: "business", EntityID: businessID,
			OldValue: models.JSONMap{"status": current.Status, "name": current.Name},
			NewValue: models.JSONMap{"status": models.BusinessStatusSuspended, "reason": reason, "name": current.Name}})
	})
	if err != nil {
		return nil, err
	}
	return s.Business(ctx, businessID)
}

func (s *Service) Reactivate(ctx context.Context, businessID, actorID string) (*BusinessDetail, error) {
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		var current struct {
			Name   string  `db:"name"`
			Status string  `db:"status"`
			Reason *string `db:"suspended_reason"`
		}
		if err := tx.GetContext(ctx, &current, `SELECT name, status, suspended_reason FROM businesses WHERE id=$1 AND NOT deleted FOR UPDATE`, businessID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		if current.Status != models.BusinessStatusSuspended {
			return ErrNotSuspended
		}
		if _, err := tx.ExecContext(ctx, `UPDATE businesses SET status='active', suspended_at=NULL, suspended_reason=NULL,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, businessID); err != nil {
			return err
		}
		old := models.JSONMap{"status": current.Status, "name": current.Name}
		if current.Reason != nil {
			old["reason"] = *current.Reason
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, BusinessID: businessID,
			Action: "reactivate_business", EntityType: "business", EntityID: businessID,
			OldValue: old, NewValue: models.JSONMap{"status": models.BusinessStatusActive, "name": current.Name}})
	})
	if err != nil {
		return nil, err
	}
	return s.Business(ctx, businessID)
}

// Extend gives a business months of PayLanggan for free, counted from the end
// of the paid period (or from today when it has already ended).
func (s *Service) Extend(ctx context.Context, businessID string, months int, note, actorID string) (*BusinessDetail, error) {
	if months < 1 || months > 12 {
		return nil, ErrMonths
	}
	note, err := cleanNote(note)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		var current struct {
			Status      string     `db:"status"`
			PaidThrough *time.Time `db:"paid_through"`
		}
		if err := tx.GetContext(ctx, &current, `SELECT s.status, s.paid_through FROM platform_subscriptions s
 JOIN businesses b ON b.id=s.business_id WHERE s.business_id=$1 AND NOT b.deleted FOR UPDATE OF s`, businessID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNoSubscription
			}
			return err
		}
		var updated struct {
			Status      string    `db:"status"`
			PaidThrough time.Time `db:"paid_through"`
		}
		// Extending also ends a trial, the grace period or inactive mode.
		if err := tx.GetContext(ctx, &updated, `UPDATE platform_subscriptions SET
 status=CASE WHEN status='cancelled' THEN 'cancelled' ELSE 'active' END,
 reactivated_at=CASE WHEN status='inactive' THEN NOW() AT TIME ZONE 'UTC' ELSE reactivated_at END,
 grace_ends_at=NULL, inactive_at=NULL,
 billing_anchor=COALESCE(billing_anchor, NOW() AT TIME ZONE 'UTC'),
 paid_through=GREATEST(COALESCE(paid_through, NOW() AT TIME ZONE 'UTC'), NOW() AT TIME ZONE 'UTC') + make_interval(months => $2),
 next_billing_date=GREATEST(COALESCE(paid_through, NOW() AT TIME ZONE 'UTC'), NOW() AT TIME ZONE 'UTC') + make_interval(months => $2),
 updated_at=NOW() AT TIME ZONE 'UTC'
 WHERE business_id=$1 RETURNING status, paid_through`, businessID, months); err != nil {
			return err
		}
		old := models.JSONMap{"status": current.Status}
		if current.PaidThrough != nil {
			old["paid_through"] = current.PaidThrough.Format(time.RFC3339)
		}
		next := models.JSONMap{"status": updated.Status, "paid_through": updated.PaidThrough.Format(time.RFC3339), "months": months}
		if note != "" {
			next["note"] = note
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, BusinessID: businessID,
			Action: "extend_platform_subscription", EntityType: "platform_subscription", EntityID: businessID,
			OldValue: old, NewValue: next})
	})
	if err != nil {
		return nil, err
	}
	return s.Business(ctx, businessID)
}

type lockedInvoice struct {
	ID          string    `db:"id"`
	BusinessID  string    `db:"business_id"`
	Status      string    `db:"status"`
	Amount      int64     `db:"amount"`
	PeriodStart time.Time `db:"period_start"`
	PeriodEnd   time.Time `db:"period_end"`
}

// MarkInvoicePaid settles a platform invoice paid outside Xendit, such as a
// bank transfer. Open checkout links for it are closed.
func (s *Service) MarkInvoicePaid(ctx context.Context, invoiceID, note, actorID string) (*PlatformInvoice, error) {
	if !utils.IsID(invoiceID) {
		return nil, utils.ErrNotFound
	}
	note, err := cleanNote(note)
	if err != nil {
		return nil, err
	}
	// Xendit calls stay outside the transaction. The transaction then checks
	// that no other checkout was opened in the meantime.
	cancelled, err := s.closeCheckouts(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	var businessID string
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		var inv lockedInvoice
		if err := tx.GetContext(ctx, &inv, `SELECT id, business_id, status, amount, period_start, period_end
 FROM platform_invoices WHERE id=$1 FOR UPDATE`, invoiceID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		businessID = inv.BusinessID
		if inv.Status != "pending" {
			return ErrInvoiceNotPending
		}
		// A pending charge, or one just sent to Xendit, may still debit the
		// card. A charge left "creating" longer than the worker's sweep age
		// has no known outcome: it is handed to review instead of blocking.
		var charge struct {
			ID     string `db:"id"`
			Status string `db:"status"`
			Fresh  bool   `db:"fresh"`
		}
		err := tx.GetContext(ctx, &charge, `SELECT id, status,
 created_at >= (NOW() AT TIME ZONE 'UTC') - INTERVAL '5 minutes' AS fresh
 FROM platform_autopay_charges WHERE invoice_id=$1 FOR UPDATE`, invoiceID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		hasCharge := err == nil
		if hasCharge && (charge.Status == "pending" || (charge.Status == "creating" && charge.Fresh)) {
			return ErrChargeInFlight
		}
		if hasCharge && charge.Status == "creating" {
			if _, err := tx.ExecContext(ctx, `UPDATE platform_autopay_charges SET status='review_required',
 failure_code='charge_outcome_uncertain', updated_at=NOW() AT TIME ZONE 'UTC' WHERE id=$1`, charge.ID); err != nil {
				return err
			}
		}
		var open []string
		if err := tx.SelectContext(ctx, &open, `SELECT id FROM platform_checkout_sessions WHERE invoice_id=$1 AND
 (status='active' OR (status='creating' AND created_at >= (NOW() AT TIME ZONE 'UTC') - INTERVAL '2 minutes'))`, invoiceID); err != nil {
			return err
		}
		for _, id := range open {
			if !cancelled[id] {
				return ErrCheckoutStarting
			}
		}
		if err := platformbilling.MarkInvoicePaid(ctx, tx, inv.BusinessID, inv.ID, inv.PeriodStart, inv.PeriodEnd); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE platform_checkout_sessions SET status='expired', updated_at=NOW() AT TIME ZONE 'UTC'
 WHERE invoice_id=$1 AND status IN ('creating','active')`, invoiceID); err != nil {
			return err
		}
		next := models.JSONMap{"status": "paid", "amount": inv.Amount, "period_start": inv.PeriodStart.Format("2006-01-02"), "method": "manual"}
		if len(cancelled) > 0 {
			next["checkouts_cancelled"] = len(cancelled)
		}
		if note != "" {
			next["note"] = note
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, BusinessID: inv.BusinessID,
			Action: "mark_platform_invoice_paid", EntityType: "platform_invoice", EntityID: inv.ID,
			OldValue: models.JSONMap{"status": inv.Status}, NewValue: next})
	})
	if err != nil {
		return nil, err
	}
	return s.platformInvoice(ctx, businessID, invoiceID)
}

// closeCheckouts makes every open checkout of the invoice unpayable at Xendit
// and returns the sessions it closed. A session that is already paid, or that
// cannot be cancelled, stops the manual payment. A session still being
// created is too young to know about, unless the worker's sweep age (two
// minutes) has passed: then it was never handed to the payer.
func (s *Service) closeCheckouts(ctx context.Context, invoiceID string) (map[string]bool, error) {
	var rows []struct {
		ID        string  `db:"id"`
		Reference string  `db:"reference_id"`
		SessionID *string `db:"provider_session_id"`
		Status    string  `db:"status"`
		Fresh     bool    `db:"fresh"`
	}
	if err := s.db.SelectContext(ctx, &rows, `SELECT id, reference_id, provider_session_id, status,
 created_at >= (NOW() AT TIME ZONE 'UTC') - INTERVAL '2 minutes' AS fresh
 FROM platform_checkout_sessions WHERE invoice_id=$1 AND status IN ('creating','active')`, invoiceID); err != nil {
		return nil, err
	}
	cancelled := map[string]bool{}
	for _, row := range rows {
		if row.Status == "creating" && row.SessionID == nil {
			if row.Fresh {
				return nil, ErrCheckoutStarting
			}
			continue
		}
		if row.SessionID == nil || s.sessions == nil {
			return nil, ErrCheckoutCancel
		}
		session, err := s.sessions.GetCardSession(ctx, *row.SessionID, row.Reference)
		if err != nil {
			return nil, ErrCheckoutCancel
		}
		switch session.Status {
		case "COMPLETED":
			return nil, ErrCheckoutPaid
		case "EXPIRED", "CANCELED":
		case "ACTIVE":
			if _, err = s.sessions.CancelHostedSession(ctx, *row.SessionID, row.Reference); err != nil {
				// The payer may have finished paying a moment ago.
				if again, getErr := s.sessions.GetCardSession(ctx, *row.SessionID, row.Reference); getErr == nil && again.Status == "COMPLETED" {
					return nil, ErrCheckoutPaid
				}
				return nil, ErrCheckoutCancel
			}
		default:
			return nil, ErrCheckoutCancel
		}
		cancelled[row.ID] = true
	}
	return cancelled, nil
}

func (s *Service) platformInvoice(ctx context.Context, businessID, invoiceID string) (*PlatformInvoice, error) {
	rows, _, err := s.repo.PlatformInvoices(ctx, businessID, "", 1, 100)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID == invoiceID {
			return &rows[i], nil
		}
	}
	return nil, utils.ErrNotFound
}

// ResolveCharge settles an autopay charge that the worker could not verify.
// "succeeded" marks the invoice paid; "failed" closes the charge so the
// business pays the invoice through checkout.
func (s *Service) ResolveCharge(ctx context.Context, chargeID, outcome, note, actorID string) error {
	if !utils.IsID(chargeID) {
		return utils.ErrNotFound
	}
	if outcome != "succeeded" && outcome != "failed" {
		return ErrOutcome
	}
	note, err := cleanNote(note)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		var row struct {
			ChargeStatus  string    `db:"charge_status"`
			FailureCode   *string   `db:"failure_code"`
			InvoiceID     string    `db:"invoice_id"`
			BusinessID    string    `db:"business_id"`
			InvoiceStatus string    `db:"invoice_status"`
			PeriodStart   time.Time `db:"period_start"`
			PeriodEnd     time.Time `db:"period_end"`
		}
		if err := tx.GetContext(ctx, &row, `SELECT ac.status AS charge_status, ac.failure_code, i.id AS invoice_id,
 i.business_id, i.status AS invoice_status, i.period_start, i.period_end
 FROM platform_autopay_charges ac JOIN platform_invoices i ON i.id=ac.invoice_id
 WHERE ac.id=$1 FOR UPDATE OF ac, i`, chargeID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		if row.ChargeStatus != "review_required" {
			return ErrChargeNotReview
		}
		code := "operator_marked_failed"
		if outcome == "succeeded" {
			code = ""
			if row.InvoiceStatus == "pending" {
				if err := platformbilling.MarkInvoicePaid(ctx, tx, row.BusinessID, row.InvoiceID, row.PeriodStart, row.PeriodEnd); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE platform_autopay_charges SET status=$2, failure_code=NULLIF($3,''),
 updated_at=NOW() AT TIME ZONE 'UTC' WHERE id=$1`, chargeID, outcome, code); err != nil {
			return err
		}
		old := models.JSONMap{"status": "review_required"}
		if row.FailureCode != nil {
			old["failure_code"] = *row.FailureCode
		}
		next := models.JSONMap{"status": outcome, "invoice_id": row.InvoiceID}
		if note != "" {
			next["note"] = note
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, BusinessID: row.BusinessID,
			Action: "resolve_platform_charge", EntityType: "platform_autopay_charge", EntityID: chargeID,
			OldValue: old, NewValue: next})
	})
}

// CreateSuperAdmin adds a Super Admin with a random password, returned once.
func (s *Service) CreateSuperAdmin(ctx context.Context, name, email, actorID string) (*CreatedMember, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if n := utf8.RuneCountInString(name); n < 2 || n > 100 {
		return nil, ErrMemberInput
	}
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email || len(email) > 254 {
		return nil, ErrMemberInput
	}
	password, err := randomPassword()
	if err != nil {
		return nil, err
	}
	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	created := &CreatedMember{Password: password}
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		var taken bool
		if err := tx.GetContext(ctx, &taken, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(email)=$1)`, email); err != nil {
			return err
		}
		if taken {
			return ErrEmailTaken
		}
		if err := tx.GetContext(ctx, &created.TeamMember, `INSERT INTO users (business_id, name, email, password, role, created_at, updated_at)
 VALUES (NULL, $1, $2, $3, 'super_admin', (NOW() AT TIME ZONE 'UTC'), (NOW() AT TIME ZONE 'UTC'))
 RETURNING id, name, email, role, created_at, deactivated_at`, name, email, hash); err != nil {
			var pg *pq.Error
			if errors.As(err, &pg) && pg.Code == "23505" {
				return ErrEmailTaken
			}
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID,
			Action: "create_super_admin", EntityType: "user", EntityID: created.ID,
			NewValue: models.JSONMap{"name": name, "email": email}})
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// DeactivateSuperAdmin revokes a Super Admin's access and ends its sessions.
func (s *Service) DeactivateSuperAdmin(ctx context.Context, targetID, actorID string) (*TeamMember, error) {
	if !utils.IsID(targetID) {
		return nil, utils.ErrNotFound
	}
	if targetID == actorID {
		return nil, ErrDeactivateSelf
	}
	var member TeamMember
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		// Lock every active Super Admin so two operators cannot remove the
		// last two at the same time.
		var active []string
		if err := tx.SelectContext(ctx, &active, `SELECT id FROM users WHERE business_id IS NULL AND role='super_admin'
 AND deactivated_at IS NULL ORDER BY id FOR UPDATE`); err != nil {
			return err
		}
		if err := tx.GetContext(ctx, &member, `SELECT id, name, email, role, created_at, deactivated_at FROM users
 WHERE id=$1 AND business_id IS NULL AND role='super_admin'`, targetID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		if member.DeactivatedAt != nil {
			return ErrAlreadyInactive
		}
		if len(active) <= 1 {
			return ErrLastSuperAdmin
		}
		if err := tx.GetContext(ctx, &member.DeactivatedAt, `UPDATE users SET deactivated_at=NOW(), password_version=password_version+1,
 updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1 RETURNING deactivated_at`, targetID); err != nil {
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID,
			Action: "deactivate_super_admin", EntityType: "user", EntityID: targetID,
			OldValue: models.JSONMap{"name": member.Name, "email": member.Email, "active": true},
			NewValue: models.JSONMap{"name": member.Name, "email": member.Email, "active": false}})
	})
	if err != nil {
		return nil, err
	}
	return &member, nil
}

func randomPassword() (string, error) {
	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "PL-" + hex.EncodeToString(raw), nil
}

// Trends returns the ranged platform dashboard for [from, to] at the given
// granularity, with a comparison against the period right before it. The range
// is validated like the business dashboard, but always in UTC.
func (s *Service) Trends(ctx context.Context, from, to, granularity string) (*PlatformTrends, error) {
	start, end, err := revenuesvc.ParseDashboardRange(from, to, granularity, time.UTC, time.Now())
	if err != nil {
		return nil, fmt.Errorf("%w: %s", utils.ErrBadRequest, err.Error())
	}
	series, err := s.repo.TrendSeries(ctx, start, end, granularity)
	if err != nil {
		return nil, err
	}
	prevStart, prevEnd := revenuesvc.PreviousRange(start, end, granularity)
	prevSeries, err := s.repo.TrendSeries(ctx, prevStart, prevEnd, granularity)
	if err != nil {
		return nil, err
	}
	return &PlatformTrends{
		From: from, To: to, Timezone: "UTC", Granularity: granularity, Series: series,
		Comparison: buildTrendComparison(prevStart, prevEnd, series, prevSeries),
	}, nil
}

func sumTrends(series []PlatformTrendPoint) PlatformTrendTotals {
	var totals PlatformTrendTotals
	for _, point := range series {
		totals.Revenue += point.Revenue
		totals.NewBusinesses += point.NewBusinesses
	}
	return totals
}

func buildTrendComparison(prevStart, prevEnd time.Time, current, previous []PlatformTrendPoint) *PlatformTrendComparison {
	cur, prev := sumTrends(current), sumTrends(previous)
	return &PlatformTrendComparison{
		PreviousFrom: prevStart.Format("2006-01-02"),
		PreviousTo:   prevEnd.AddDate(0, 0, -1).Format("2006-01-02"),
		Current:      cur,
		Previous:     prev,
		Change: PlatformTrendChange{
			Revenue:       revenuesvc.PercentChange(float64(cur.Revenue), float64(prev.Revenue)),
			NewBusinesses: revenuesvc.PercentChange(float64(cur.NewBusinesses), float64(prev.NewBusinesses)),
		},
		PreviousSeries: previous,
	}
}
