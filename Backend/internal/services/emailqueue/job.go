// Package emailqueue builds the worker job that drains every outgoing email
// queue: invoice emails, checkout emails (receipts, payment failures, trials
// and reminders), customer portal links and password resets.
package emailqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/services/portal"
	"pay-langgan/internal/worker"
)

// Queues holds the services that own each queue.
type Queues struct {
	Config   *config.Config
	Invoices *billing.InvoiceService
	Auth     *identity.AuthService
	Portal   *portal.Service
	// Platform sends PayLanggan's own emails to business admins (optional).
	Platform interface {
		RunEmailBatch(ctx context.Context) error
	}
	// Now is the clock used for reminder scheduling (tests replace it).
	Now func() time.Time
	// Locker, when set, lets only one replica queue reminders at a time. The
	// queues themselves are claimed with SKIP LOCKED and need no lock.
	Locker worker.Locker
	// Interval and Timeout override the polling delay and the bound on one
	// pass over all queues; zero keeps the defaults below.
	Interval time.Duration
	Timeout  time.Duration
	// Logger, when set, receives a line for every reminder pass that queued
	// reminders and a warning when invoice reminders were missed.
	Logger *slog.Logger
}

const (
	pollInterval     = 5 * time.Second
	reminderInterval = time.Minute
	// runTimeout bounds one pass over all queues. In-flight SMTP sends are
	// not aborted by it (the mailer finishes the conversation) and every
	// claimed job keeps its own lease, so a timeout never causes a resend.
	runTimeout = 4 * time.Minute
	// missedLookback bounds how far back the first reminder pass counts
	// missed invoice reminders.
	missedLookback = 24 * time.Hour
)

// Job returns the "email" worker job. Reminders are queued at most once a
// minute; the queues are polled every few seconds. A failing queue does not
// stop the others.
func (q Queues) Job() worker.Job {
	now := q.Now
	if now == nil {
		now = time.Now
	}
	interval, timeout := pollInterval, runTimeout
	if q.Interval > 0 {
		interval = q.Interval
	}
	if q.Timeout > 0 {
		timeout = q.Timeout
	}
	var mu sync.Mutex
	// lastReminders is when reminders were last due here; lastQueued is the
	// end of the last pass that ran (missed reminders are counted from it).
	var lastReminders, lastQueued time.Time
	return worker.Job{Name: "email", Interval: interval, Timeout: timeout, Quiet: true, Jitter: true,
		Run: func(ctx context.Context) ([]any, error) {
			if q.Config.EmailDeliveryMode == "disabled" {
				return nil, worker.ErrIdle
			}
			var errs []error
			mu.Lock()
			due := now().Sub(lastReminders) >= reminderInterval
			if due {
				lastReminders = now()
			}
			mu.Unlock()
			if due {
				queue := func(ctx context.Context) error {
					at := now()
					mu.Lock()
					since := lastQueued
					mu.Unlock()
					// The first pass of a process also counts reminders missed
					// while no worker ran (up to a day back; a restart within
					// that day may count some of them again).
					if since.IsZero() {
						since = at.Add(-missedLookback)
					}
					result, err := q.Invoices.QueueReminders(ctx, at, since)
					if err != nil {
						return err
					}
					mu.Lock()
					lastQueued = at
					mu.Unlock()
					q.logReminders(result)
					return nil
				}
				var err error
				if q.Locker != nil {
					err = worker.WithLock(ctx, q.Locker, worker.LockEmailReminders, queue)
				} else {
					err = queue(ctx)
				}
				// Another replica holding the lock is queueing them this round.
				if err != nil && !errors.Is(err, worker.ErrLocked) {
					errs = append(errs, fmt.Errorf("reminders: %w", err))
				}
			}
			if err := q.Auth.RunPasswordResetBatch(ctx); err != nil {
				errs = append(errs, fmt.Errorf("password resets: %w", err))
			}
			if err := q.Portal.RunEmailBatch(ctx); err != nil {
				errs = append(errs, fmt.Errorf("portal links: %w", err))
			}
			if q.Platform != nil {
				if err := q.Platform.RunEmailBatch(ctx); err != nil {
					errs = append(errs, fmt.Errorf("platform emails: %w", err))
				}
			}
			invoices, err := q.Invoices.RunEmailBatch(ctx, q.Config)
			if err != nil {
				errs = append(errs, fmt.Errorf("invoice emails: %w", err))
			}
			checkout, err := q.Invoices.RunCheckoutEmailBatch(ctx, q.Config)
			if err != nil {
				errs = append(errs, fmt.Errorf("checkout emails: %w", err))
			}
			attrs := []any{
				"invoice_sent", invoices.Sent, "invoice_failed", invoices.Failed, "invoice_cancelled", invoices.Cancelled,
				"checkout_sent", checkout.Sent, "checkout_failed", checkout.Failed, "checkout_cancelled", checkout.Cancelled,
			}
			if err := errors.Join(errs...); err != nil {
				return attrs, err
			}
			if invoices == (billing.EmailBatchResult{}) && checkout == (billing.EmailBatchResult{}) {
				return attrs, worker.ErrIdle
			}
			return attrs, nil
		}}
}

func (q Queues) logReminders(result billing.ReminderResult) {
	if q.Logger == nil {
		return
	}
	if result.Trials > 0 || result.Invoices > 0 {
		q.Logger.Info("email_reminders_queued", "trial_ending", result.Trials, "invoice_due", result.Invoices, "invoice_overdue", result.Overdue)
	}
	if result.Missed > 0 {
		q.Logger.Warn("invoice_reminders_missed", "count", result.Missed,
			"note", "invoice reminder window closed without a reminder (worker not running or reminders queued too late)")
	}
}
