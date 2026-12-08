package platformbilling

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/emailrender"
	"pay-langgan/internal/services/mailer"
)

// PlatformEmails is the queue of PayLanggan emails to business admins.
var PlatformEmails = delivery.Spec{Table: "platform_email_deliveries", MaxAttempts: 8, Lease: 5 * time.Minute,
	BaseDelay: time.Minute, MaxDelay: 6 * time.Hour, HasSentAt: true}

// Mailer sends the queued PayLanggan emails (reminders, inactive notices,
// price changes). It runs in the worker's email job.
type Mailer struct {
	db  *database.DB
	cfg *config.Config
}

func NewMailer(db *database.DB, cfg *config.Config) *Mailer { return &Mailer{db: db, cfg: cfg} }

type emailJob struct {
	ID        string `db:"id"`
	Recipient string `db:"recipient"`
	Props     []byte `db:"props"`
	Attempts  int    `db:"attempts"`
}

// RunEmailBatch sends up to cfg.EmailBatchLimit() queued emails.
func (m *Mailer) RunEmailBatch(ctx context.Context) error {
	if m.cfg.EmailDeliveryMode == "disabled" {
		return nil
	}
	if err := delivery.Sweep(ctx, m.db, PlatformEmails); err != nil {
		return err
	}
	base := strings.TrimRight(strings.TrimSpace(m.cfg.AppPublicURL), "/")
	for i := 0; i < m.cfg.EmailBatchLimit() && ctx.Err() == nil; i++ {
		job := &emailJob{}
		ok, err := delivery.Claim(ctx, m.db, PlatformEmails, "id,recipient,props,attempts", job)
		if err != nil || !ok {
			return err
		}
		if err = m.deliver(ctx, base, job); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mailer) deliver(ctx context.Context, base string, job *emailJob) error {
	var notice Notice
	if err := json.Unmarshal(job.Props, &notice); err != nil || notice.Subject == "" {
		_, err := delivery.Retry(ctx, m.db, PlatformEmails, job.ID, job.Attempts, delivery.Permanent("render_failed", fmt.Errorf("invalid notice")))
		return err
	}
	if suppressed, err := delivery.Suppressed(ctx, m.db, job.Recipient); err != nil {
		_, err = delivery.Retry(ctx, m.db, PlatformEmails, job.ID, job.Attempts, err)
		return err
	} else if suppressed {
		return delivery.Cancel(ctx, m.db, PlatformEmails, job.ID, job.Attempts, "recipient_suppressed")
	}
	rendered, err := emailrender.Call(ctx, m.cfg, "platform-notice", map[string]any{
		"brand": map[string]string{"name": "PayLanggan", "brandColor": "#3B4EFF"}, "recipient": job.Recipient,
		"subject": notice.Subject, "heading": notice.Heading, "paragraphs": notice.Paragraphs, "items": notice.Items,
		"actionLabel": notice.ActionLabel, "actionUrl": base + notice.ActionPath,
	})
	if err != nil {
		_, err = delivery.Retry(ctx, m.db, PlatformEmails, job.ID, job.Attempts, err)
		return err
	}
	if ctx.Err() != nil {
		return delivery.Release(ctx, m.db, PlatformEmails, job.ID, job.Attempts)
	}
	status, err := delivery.Send(ctx, m.cfg, fmt.Sprintf("platform-notice-%s.html", job.ID), mailer.Message{
		To: job.Recipient, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text,
		MessageID: "platform-notice-" + job.ID, FromName: delivery.SenderName(m.cfg, ""),
	})
	if err != nil {
		_, err = delivery.Retry(ctx, m.db, PlatformEmails, job.ID, job.Attempts, err)
		return err
	}
	return delivery.Finish(ctx, m.db, PlatformEmails, job.ID, job.Attempts, status)
}
