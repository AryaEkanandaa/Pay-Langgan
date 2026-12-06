package billing

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
)

type EmailReminderPreferences struct {
	Enabled   bool       `db:"enabled" json:"enabled"`
	EnabledAt *time.Time `db:"enabled_at" json:"enabled_at,omitempty"`
}

func (s *InvoiceService) ReminderPreferences(ctx context.Context, business string) (EmailReminderPreferences, error) {
	var p EmailReminderPreferences
	err := s.db.GetContext(ctx, &p, `SELECT COALESCE(p.enabled,FALSE) enabled,p.enabled_at FROM businesses b LEFT JOIN email_reminder_preferences p ON p.business_id=b.id WHERE b.id=$1`, business)
	return p, err
}

// SetReminderPreferences turns reminder emails on or off for a business and
// records who changed it.
func (s *InvoiceService) SetReminderPreferences(ctx context.Context, business string, enabled bool, actorID string) (EmailReminderPreferences, error) {
	before, err := s.ReminderPreferences(ctx, business)
	if err != nil {
		return EmailReminderPreferences{}, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return EmailReminderPreferences{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO email_reminder_preferences(business_id,enabled) VALUES($1,$2) ON CONFLICT(business_id) DO UPDATE SET enabled=EXCLUDED.enabled,enabled_at=CASE WHEN EXCLUDED.enabled AND NOT email_reminder_preferences.enabled THEN NOW() ELSE email_reminder_preferences.enabled_at END`, business, enabled); err != nil {
		return EmailReminderPreferences{}, err
	}
	if before.Enabled != enabled {
		entry := audit.Entry(business, actorID, "update_email_reminders", "business", business,
			models.JSONMap{"enabled": before.Enabled}, models.JSONMap{"enabled": enabled})
		if err = audit.Record(ctx, tx, entry); err != nil {
			return EmailReminderPreferences{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return EmailReminderPreferences{}, err
	}
	return s.ReminderPreferences(ctx, business)
}

// Only new records since opt-in are eligible, and each kind is uniquely queued.
// Invoice reminders go out from InvoiceDueLead before the due date until
// InvoiceDueGrace after it, while the invoice is unpaid. A reminder queued
// after the due date uses the "overdue" text. Later than the grace period no
// reminder is sent: it is counted as missed instead.
const (
	InvoiceDueLead  = 24 * time.Hour
	InvoiceDueGrace = 6 * time.Hour
)

// ReminderResult counts what one QueueReminders pass did.
type ReminderResult struct {
	Trials   int
	Invoices int
	// Overdue is how many of Invoices were already past their due date.
	Overdue int
	// Missed counts eligible invoices whose reminder window closed in
	// (since, at] without a reminder (for example while no worker ran).
	Missed int
}

// QueueDueReminders queues the reminders that are due at at.
func (s *InvoiceService) QueueDueReminders(ctx context.Context, at time.Time) error {
	_, err := s.QueueReminders(ctx, at, time.Time{})
	return err
}

// invoiceReminderFrom is the eligibility of an invoice_due reminder except
// the due date window: the business opted in, the customer did not opt out,
// and the invoice was created after opt-in and is still unpaid.
const invoiceReminderFrom = ` FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id JOIN businesses b ON b.id=c.business_id JOIN email_reminder_preferences p ON p.business_id=b.id
 WHERE p.enabled AND b.status='active' AND NOT b.deleted AND c.reminder_opt_out_at IS NULL AND s.status IN ('pending','active') AND i.status='pending' AND i.amount>0 AND i.created_at>=(p.enabled_at AT TIME ZONE 'UTC')
 AND NOT EXISTS(SELECT 1 FROM checkout_email_deliveries e WHERE e.invoice_id=i.id AND e.event_type='invoice_due')`

// QueueReminders queues trial-ending and invoice reminders that are due at
// at, and counts invoice reminders missed since the previous pass (since;
// zero means one minute before at).
func (s *InvoiceService) QueueReminders(ctx context.Context, at, since time.Time) (ReminderResult, error) {
	var result ReminderResult
	at = at.UTC()
	if since.IsZero() || !since.Before(at) {
		since = at.Add(-time.Minute)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var trials []string
	err = tx.SelectContext(ctx, &trials, `SELECT s.id FROM subscriptions s JOIN customers c ON c.id=s.customer_id JOIN businesses b ON b.id=c.business_id JOIN email_reminder_preferences p ON p.business_id=b.id WHERE p.enabled AND b.status='active' AND NOT b.deleted AND c.reminder_opt_out_at IS NULL AND s.status='trial' AND s.created_at>=(p.enabled_at AT TIME ZONE 'UTC') AND s.trial_ends_at>$1 AND s.trial_ends_at<=$2 AND NOT EXISTS(SELECT 1 FROM checkout_email_deliveries e WHERE e.subscription_id=s.id AND e.event_type='trial_ending') ORDER BY s.trial_ends_at LIMIT 100`, at, at.Add(72*time.Hour))
	if err != nil {
		return result, err
	}
	for _, id := range trials {
		if err = queueTrialReminder(ctx, tx, id); err != nil {
			return result, err
		}
	}
	result.Trials = len(trials)
	var invoices []struct {
		ID             string    `db:"id"`
		SubscriptionID string    `db:"subscription_id"`
		DueDate        time.Time `db:"due_date"`
	}
	err = tx.SelectContext(ctx, &invoices, `SELECT i.id,i.subscription_id,i.due_date`+invoiceReminderFrom+`
 AND i.due_date>$1 AND i.due_date<=$2 ORDER BY i.due_date LIMIT 100`, at.Add(-InvoiceDueGrace), at.Add(InvoiceDueLead))
	if err != nil {
		return result, err
	}
	for _, i := range invoices {
		if err = queueCheckoutEmail(ctx, tx, "invoice_due", i.SubscriptionID, &i.ID, nil); err != nil {
			return result, err
		}
		if !i.DueDate.After(at) {
			result.Overdue++
		}
	}
	result.Invoices = len(invoices)
	if err = tx.GetContext(ctx, &result.Missed, `SELECT COUNT(*)`+invoiceReminderFrom+`
 AND i.due_date>$1 AND i.due_date<=$2`, since.Add(-InvoiceDueGrace), at.Add(-InvoiceDueGrace)); err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func queueTrialReminder(ctx context.Context, tx *sqlx.Tx, id string) error {
	// No invented post-trial price; use the current plan only for the reminder title.
	return queueCheckoutEmail(ctx, tx, "trial_ending", id, nil, nil)
}

func (s *InvoiceService) reminderEligible(ctx context.Context, id string) (bool, error) {
	var eligible bool
	err := s.db.GetContext(ctx, &eligible, `SELECT COALESCE(COALESCE(p.enabled,FALSE) AND b.status='active' AND NOT b.deleted AND c.reminder_opt_out_at IS NULL AND
 CASE WHEN e.event_type='trial_ending' THEN s.status='trial' AND s.created_at>=(p.enabled_at AT TIME ZONE 'UTC') AND s.trial_ends_at>(NOW() AT TIME ZONE 'UTC')
 WHEN e.event_type='invoice_due' THEN s.status IN ('pending','active') AND i.status='pending' AND i.due_date>(NOW() AT TIME ZONE 'UTC')-INTERVAL '6 hours' /* InvoiceDueGrace */ AND i.created_at>=(p.enabled_at AT TIME ZONE 'UTC') ELSE TRUE END,FALSE)
 FROM checkout_email_deliveries e JOIN subscriptions s ON s.id=e.subscription_id JOIN customers c ON c.id=s.customer_id JOIN businesses b ON b.id=e.business_id LEFT JOIN invoices i ON i.id=e.invoice_id LEFT JOIN email_reminder_preferences p ON p.business_id=b.id WHERE e.id=$1`, id)
	return eligible, err
}
