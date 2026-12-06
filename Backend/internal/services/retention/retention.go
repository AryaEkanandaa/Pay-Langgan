// Package retention removes data the product no longer needs, in small
// batches so no statement holds many row locks or bloats one transaction:
//
//   - rendered email bodies (rendered_html) 90 days after sending;
//   - finished email deliveries a year after they were queued, once their
//     public link has expired;
//   - business webhook logs after 90 days;
//   - processed payment webhook events 90 days after processing (unprocessed
//     and dead-letter events are kept for operators).
//
// It runs as the "retention" worker job under its own advisory lock.
package retention

import (
	"context"
	"fmt"
	"time"

	"pay-langgan/internal/database"
)

// Retention periods.
const (
	RenderedHTMLAge = 90 * 24 * time.Hour
	DeliveryAge     = 365 * 24 * time.Hour
	WebhookAge      = 90 * 24 * time.Hour
)

// Result counts the rows changed by one run.
type Result struct {
	HTMLCleared          int64
	DeliveriesDeleted    int64
	WebhookLogsDeleted   int64
	WebhookEventsDeleted int64
}

// Empty reports whether the run changed nothing.
func (r Result) Empty() bool { return r == Result{} }

// Service runs the retention steps on the worker pool.
type Service struct {
	db *database.DB
	// pause is the delay between batches, giving other work room.
	pause time.Duration
}

func NewService(db *database.DB) *Service {
	return &Service{db: db, pause: 50 * time.Millisecond}
}

// step is one batched statement. Its SQL changes at most $2 rows chosen with
// FOR UPDATE SKIP LOCKED (rows another transaction is working on are left for
// the next run) and takes the cutoff as $1.
type step struct {
	name   string
	sql    string
	cutoff func(now time.Time) any
	count  func(*Result) *int64
}

func tsz(age time.Duration) func(time.Time) any {
	return func(now time.Time) any { return now.UTC().Add(-age) }
}

var steps = []step{
	{"invoice_email_html", `UPDATE invoice_email_deliveries SET rendered_html=NULL WHERE id IN (
 SELECT id FROM invoice_email_deliveries WHERE rendered_html IS NOT NULL AND sent_at < $1
 ORDER BY sent_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(RenderedHTMLAge), func(r *Result) *int64 { return &r.HTMLCleared }},
	{"checkout_email_html", `UPDATE checkout_email_deliveries SET rendered_html=NULL WHERE id IN (
 SELECT id FROM checkout_email_deliveries WHERE rendered_html IS NOT NULL AND sent_at < $1
 ORDER BY sent_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(RenderedHTMLAge), func(r *Result) *int64 { return &r.HTMLCleared }},
	// A delivery's public link must have expired too: resending extends it.
	{"invoice_email_deliveries", `DELETE FROM invoice_email_deliveries WHERE id IN (
 SELECT id FROM invoice_email_deliveries WHERE status NOT IN ('queued', 'sending') AND created_at < $1 AND expires_at < NOW()
 ORDER BY created_at, id LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(DeliveryAge), func(r *Result) *int64 { return &r.DeliveriesDeleted }},
	{"checkout_email_deliveries", `DELETE FROM checkout_email_deliveries WHERE id IN (
 SELECT id FROM checkout_email_deliveries WHERE status NOT IN ('queued', 'sending') AND created_at < $1 AND expires_at < NOW()
 ORDER BY created_at, id LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(DeliveryAge), func(r *Result) *int64 { return &r.DeliveriesDeleted }},
	{"business_webhook_logs", `DELETE FROM business_webhook_logs WHERE id IN (
 SELECT id FROM business_webhook_logs WHERE received_at < $1
 ORDER BY received_at, id LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(WebhookAge), func(r *Result) *int64 { return &r.WebhookLogsDeleted }},
	// processed_at is a UTC TIMESTAMP (without time zone).
	{"webhook_events", `DELETE FROM webhook_events WHERE id IN (
 SELECT id FROM webhook_events WHERE processed AND processed_at < ($1::timestamptz AT TIME ZONE 'UTC')
 ORDER BY processed_at, id LIMIT $2 FOR UPDATE SKIP LOCKED)`, tsz(WebhookAge), func(r *Result) *int64 { return &r.WebhookEventsDeleted }},
}

// Run applies every step as of now, batch rows per statement, until each
// step has nothing left or ctx ends. A step that fails stops the run; the
// rows already handled stay handled and the next run continues.
func (s *Service) Run(ctx context.Context, now time.Time, batch int) (Result, error) {
	var result Result
	if batch < 1 || batch > 10000 {
		return result, fmt.Errorf("retention batch must be 1..10000")
	}
	for _, st := range steps {
		cutoff := st.cutoff(now)
		for {
			res, err := s.db.ExecContext(ctx, st.sql, cutoff, batch)
			if err != nil {
				return result, fmt.Errorf("retention %s: %w", st.name, err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return result, fmt.Errorf("retention %s: %w", st.name, err)
			}
			*st.count(&result) += n
			if n < int64(batch) {
				break
			}
			select {
			case <-ctx.Done():
				return result, ctx.Err()
			case <-time.After(s.pause):
			}
		}
	}
	return result, nil
}
