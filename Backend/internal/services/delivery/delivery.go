// Package delivery is the shared driver for the outgoing email queues
// (invoice, checkout, customer portal and password reset). Invoice and
// checkout emails share email_deliveries (see Spec.Scope); the driver owns claiming, leasing, retry backoff, error
// classification and final state writes so all queues behave the same way.
package delivery

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/jmoiron/sqlx"
)

// Spec describes one queue table. Table, From, Filter and ClearOnFinal are
// trusted constants written in code, never user input.
type Spec struct {
	Table       string
	MaxAttempts int
	// Lease is how long a claimed job stays reserved. It must exceed the
	// longest render plus SMTP conversation so no second worker sends it.
	Lease time.Duration
	// BaseDelay and MaxDelay bound the exponential retry backoff.
	BaseDelay time.Duration
	MaxDelay  time.Duration
	// From adds joins to the claim query; the queue table is aliased q.
	From string
	// Filter adds conditions to the claim query (for example expiry).
	Filter string
	// Scope limits a queue to part of a shared table: one comparison that
	// starts with an unqualified column name, such as
	// "event_type='invoice_issued'" (the claim prefixes it with q.). It
	// applies to the claim and to every table-wide update (sweep, expiry).
	// Empty means the whole table.
	Scope string
	// ClearOnFinal is an extra SET clause applied when a job reaches a final
	// state, for example "nonce=NULL" to forget a secret.
	ClearOnFinal string
	// HasSentAt marks tables with a sent_at column.
	HasSentAt bool
}

// Specs for the four queues. Invoice emails and checkout emails share
// email_deliveries and are told apart by event_type. Link emails (portal and
// password reset) expire after 15 minutes, so they retry quickly and give up
// early.
var (
	InvoiceEmails = Spec{Table: "email_deliveries", Scope: "event_type='invoice_issued'", MaxAttempts: 8, Lease: 5 * time.Minute,
		BaseDelay: time.Minute, MaxDelay: 6 * time.Hour, Filter: "AND q.expires_at>NOW()", HasSentAt: true}
	CheckoutEmails = Spec{Table: "email_deliveries", Scope: "event_type<>'invoice_issued'", MaxAttempts: 8, Lease: 5 * time.Minute,
		BaseDelay: time.Minute, MaxDelay: 6 * time.Hour, Filter: "AND q.expires_at>NOW()", HasSentAt: true}
	PortalLinks = Spec{Table: "customer_portal_requests", MaxAttempts: 4, Lease: 2 * time.Minute,
		BaseDelay: 30 * time.Second, MaxDelay: 4 * time.Minute,
		Filter: "AND q.used_at IS NULL AND q.expires_at>NOW()", ClearOnFinal: "nonce=NULL"}
	PasswordResets = Spec{Table: "password_reset_requests", MaxAttempts: 4, Lease: 2 * time.Minute,
		BaseDelay: 30 * time.Second, MaxDelay: 4 * time.Minute,
		From:         "JOIN users u ON u.id=q.user_id",
		Filter:       "AND q.used_at IS NULL AND q.expires_at>NOW() AND lower(u.email)=q.recipient",
		ClearOnFinal: "nonce=NULL"}
)

// Final writes run even after the worker context is cancelled: a message the
// SMTP server already accepted must be recorded as sent.
const finalWriteTimeout = 5 * time.Second

// Error codes stored in last_error. They are safe to show to businesses.
const (
	CodeAttemptsExhausted = "attempts_exhausted"
	CodeLinkExpired       = "link_expired"
	CodeDeliveryFailed    = "delivery_failed"
	CodeInterrupted       = "interrupted"
)

var codePattern = regexp.MustCompile(`^[a-z_]{1,60}$`)

// Coded is implemented by errors that carry a delivery code, such as
// mailer.Error or a renderer error.
type Coded interface {
	DeliveryCode() string
	Permanent() bool
}

// Classify returns the code to store and whether retrying cannot help.
func Classify(err error) (string, bool) {
	var coded Coded
	if errors.As(err, &coded) && codePattern.MatchString(coded.DeliveryCode()) {
		return coded.DeliveryCode(), coded.Permanent()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return CodeInterrupted, false
	}
	return CodeDeliveryFailed, false
}

// Permanent wraps err with a code that is never retried.
func Permanent(code string, err error) error {
	return &codedError{code: code, permanent: true, err: err}
}

// Transient wraps err with a code that is retried.
func Transient(code string, err error) error { return &codedError{code: code, err: err} }

type codedError struct {
	code      string
	permanent bool
	err       error
}

func (e *codedError) Error() string {
	if e.err == nil {
		return e.code
	}
	return e.code + ": " + e.err.Error()
}
func (e *codedError) Unwrap() error        { return e.err }
func (e *codedError) DeliveryCode() string { return e.code }
func (e *codedError) Permanent() bool      { return e.permanent }

// Backoff returns the wait before attempt number attempts+1: BaseDelay
// doubled per attempt, capped at MaxDelay, with up to 20% jitter.
func (s Spec) Backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	delay := s.BaseDelay
	for i := 1; i < attempts && delay < s.MaxDelay; i++ {
		delay *= 2
	}
	if delay > s.MaxDelay {
		delay = s.MaxDelay
	}
	return delay + time.Duration(rand.Int64N(int64(delay)/5+1))
}

// scope is the Scope condition as an AND clause, or "".
func (s Spec) scope() string {
	if s.Scope == "" {
		return ""
	}
	return " AND (" + s.Scope + ")"
}

// qualifiedScope is scope() for the claim query, where the table is aliased q.
func (s Spec) qualifiedScope() string {
	if s.Scope == "" {
		return ""
	}
	return " AND (q." + s.Scope + ")"
}

func (s Spec) finalClause() string {
	if s.ClearOnFinal == "" {
		return ""
	}
	return "," + s.ClearOnFinal
}

// Claim reserves the oldest due job and scans the returned columns into dest.
// It returns false when nothing is due.
func Claim(ctx context.Context, db sqlx.QueryerContext, s Spec, returning string, dest any) (bool, error) {
	query := fmt.Sprintf(`UPDATE %[1]s SET status='sending',attempts=attempts+1,next_attempt_at=NOW()+$2*INTERVAL '1 second'
 WHERE id=(SELECT q.id FROM %[1]s q %[2]s WHERE q.status IN ('queued','sending') AND q.next_attempt_at<=NOW() AND q.attempts<$1 %[3]s%[5]s
 ORDER BY q.created_at, q.id FOR UPDATE OF q SKIP LOCKED LIMIT 1) RETURNING %[4]s`, s.Table, s.From, s.Filter, returning, s.qualifiedScope())
	rows, err := db.QueryxContext(ctx, query, s.MaxAttempts, int(s.Lease.Seconds()))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return false, rows.Err()
	}
	return true, rows.StructScan(dest)
}

func finalWrite(ctx context.Context, db sqlx.ExecerContext, query string, args ...any) error {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalWriteTimeout)
	defer cancel()
	_, err := db.ExecContext(writeCtx, query, args...)
	return err
}

// Finish records a successful delivery (status "sent" or "previewed").
func Finish(ctx context.Context, db sqlx.ExecerContext, s Spec, id any, attempts int, status string) error {
	if status != "sent" && status != "previewed" {
		return fmt.Errorf("invalid final delivery status %q", status)
	}
	sentAt := ""
	if s.HasSentAt {
		sentAt = ",sent_at=CASE WHEN $1::varchar='sent' THEN NOW() ELSE NULL END"
	}
	return finalWrite(ctx, db, fmt.Sprintf(`UPDATE %s SET status=$1::varchar,last_error=NULL%s%s WHERE id=$2 AND status='sending' AND attempts=$3`,
		s.Table, sentAt, s.finalClause()), status, id, attempts)
}

// Retry records a failed attempt. Permanent errors and the last attempt end
// the job as failed; other errors are retried after the backoff. It returns
// the stored code.
func Retry(ctx context.Context, db sqlx.ExecerContext, s Spec, id any, attempts int, cause error) (string, error) {
	code, permanent := Classify(cause)
	if permanent || attempts >= s.MaxAttempts {
		return code, finalWrite(ctx, db, fmt.Sprintf(`UPDATE %s SET status='failed',last_error=$1%s WHERE id=$2 AND status='sending' AND attempts=$3`,
			s.Table, s.finalClause()), code, id, attempts)
	}
	return code, finalWrite(ctx, db, fmt.Sprintf(`UPDATE %s SET status='queued',last_error=$1,next_attempt_at=NOW()+$4*INTERVAL '1 millisecond' WHERE id=$2 AND status='sending' AND attempts=$3`,
		s.Table), code, id, attempts, s.Backoff(attempts).Milliseconds())
}

// Cancel ends a job that no longer needs sending (for example the invoice
// was paid meanwhile).
func Cancel(ctx context.Context, db sqlx.ExecerContext, s Spec, id any, attempts int, code string) error {
	return finalWrite(ctx, db, fmt.Sprintf(`UPDATE %s SET status='cancelled',last_error=$1%s WHERE id=$2 AND status='sending' AND attempts=$3`,
		s.Table, s.finalClause()), code, id, attempts)
}

// Release returns a claimed job untouched (attempt not counted) when the
// worker stops before any side effect happened.
func Release(ctx context.Context, db sqlx.ExecerContext, s Spec, id any, attempts int) error {
	return finalWrite(ctx, db, fmt.Sprintf(`UPDATE %s SET status='queued',attempts=attempts-1,next_attempt_at=NOW() WHERE id=$1 AND status='sending' AND attempts=$2`,
		s.Table), id, attempts)
}

// Sweep fails jobs whose last lease expired after the final attempt (the
// worker died mid-send) so they do not stay in 'sending' forever.
func Sweep(ctx context.Context, db sqlx.ExecerContext, s Spec) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET status='failed',last_error=$2%s WHERE status IN ('queued','sending') AND attempts>=$1 AND next_attempt_at<=NOW()%s`,
		s.Table, s.finalClause(), s.scope()), s.MaxAttempts, CodeAttemptsExhausted)
	return err
}

// WritePreview stores a rendered email for EMAIL_DELIVERY_MODE=preview.
// Preview files contain live links and tokens: development use only.
func WritePreview(dir, name, html string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, filepath.Base(name)), []byte(html), 0600)
}

// Expire ends due jobs whose link expired before they could be sent. A job
// still inside its lease is left alone.
func Expire(ctx context.Context, db sqlx.ExecerContext, s Spec, status string) error {
	if status != "failed" && status != "cancelled" {
		return fmt.Errorf("invalid expiry status %q", status)
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET status=$1::varchar,last_error=$2%s WHERE status IN ('queued','sending') AND expires_at<=NOW() AND (status='queued' OR next_attempt_at<=NOW())%s`,
		s.Table, s.finalClause(), s.scope()), status, CodeLinkExpired)
	return err
}
