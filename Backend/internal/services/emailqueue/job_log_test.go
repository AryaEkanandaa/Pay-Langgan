package emailqueue

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"pay-langgan/internal/services/billing"
)

func TestLogReminders(t *testing.T) {
	var logs bytes.Buffer
	q := Queues{Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	q.logReminders(billing.ReminderResult{})
	if logs.Len() != 0 {
		t.Fatalf("an empty pass must not log: %s", logs.String())
	}
	q.logReminders(billing.ReminderResult{Invoices: 2, Overdue: 1, Missed: 3})
	out := logs.String()
	if !strings.Contains(out, "email_reminders_queued") || !strings.Contains(out, "invoice_overdue=1") ||
		!strings.Contains(out, "level=WARN msg=invoice_reminders_missed count=3") {
		t.Fatalf("logs = %s", out)
	}
	Queues{}.logReminders(billing.ReminderResult{Missed: 1}) // no logger: no panic
}
