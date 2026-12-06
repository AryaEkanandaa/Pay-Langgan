package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/mailer"
	"pay-langgan/internal/services/publiclink"
)

type checkoutEmailJob struct {
	ID           string          `db:"id"`
	Event        string          `db:"event_type"`
	Snapshot     json.RawMessage `db:"snapshot"`
	InvoiceID    *string         `db:"invoice_id"`
	BusinessID   string          `db:"business_id"`
	CustomerName string          `db:"customer_name"`
	Business     string          `db:"business_name"`
	Recipient    string          `db:"recipient"`
	Settings     json.RawMessage `db:"settings"`
	Nonce        []byte          `db:"token_nonce"`
	LegacyToken  *string         `db:"public_token"`
	TokenHash    *string         `db:"public_token_hash"`
	Attempts     int             `db:"attempts"`
	// link is the customer's invoice link, set before rendering.
	link string
}

// reminderEvent reports whether customers may opt out of an email type.
// Receipts, payment failures and trial confirmations are transactional.
func reminderEvent(event string) bool {
	return event == "trial_ending" || event == "invoice_due"
}

// RunCheckoutEmailBatch sends up to cfg.EmailBatchLimit() due receipts, payment failure notices,
// trial emails and reminders.
func (s *InvoiceService) RunCheckoutEmailBatch(ctx context.Context, cfg *config.Config) (EmailBatchResult, error) {
	var result EmailBatchResult
	if cfg.EmailDeliveryMode == "disabled" {
		return result, nil
	}
	if err := ValidateInvoiceEmailConfig(cfg); err != nil {
		return result, err
	}
	spec := delivery.CheckoutEmails
	if err := delivery.Sweep(ctx, s.db, spec); err != nil {
		return result, err
	}
	if err := delivery.Expire(ctx, s.db, spec, "failed"); err != nil {
		return result, err
	}
	for count := 0; count < cfg.EmailBatchLimit() && ctx.Err() == nil; count++ {
		var job checkoutEmailJob
		ok, err := delivery.Claim(ctx, s.db, spec, "id,event_type,snapshot,invoice_id,business_id,business_name,customer_name,recipient,settings,token_nonce,public_token,public_token_hash,attempts", &job)
		if err != nil || !ok {
			return result, err
		}
		outcome, err := s.deliverCheckoutEmail(ctx, cfg, &job)
		if err != nil {
			return result, err
		}
		result.add(outcome)
	}
	return result, nil
}

func (s *InvoiceService) deliverCheckoutEmail(ctx context.Context, cfg *config.Config, job *checkoutEmailJob) (EmailBatchResult, error) {
	spec := delivery.CheckoutEmails
	retry := func(cause error) (EmailBatchResult, error) {
		_, err := delivery.Retry(ctx, s.db, spec, job.ID, job.Attempts, cause)
		return EmailBatchResult{Failed: 1}, err
	}
	cancel := func(code string) (EmailBatchResult, error) {
		return EmailBatchResult{Cancelled: 1}, delivery.Cancel(ctx, s.db, spec, job.ID, job.Attempts, code)
	}
	switch job.Event {
	case "trial_ending", "invoice_due":
		eligible, err := s.reminderEligible(ctx, job.ID)
		if err != nil {
			return retry(err)
		}
		if !eligible {
			return cancel("reminder_not_applicable")
		}
	case "payment_failed":
		var pending bool
		if err := s.db.GetContext(ctx, &pending, `SELECT status='pending' FROM invoices WHERE id=$1`, job.InvoiceID); err != nil {
			return retry(err)
		}
		if !pending {
			return cancel("invoice_not_pending")
		}
	}
	if suppressed, err := delivery.Suppressed(ctx, s.db, job.Recipient); err != nil {
		return retry(err)
	} else if suppressed {
		return cancel("recipient_suppressed")
	}
	prepared, _, err := PrepareInvoiceEmailAppearance(job.Settings, cfg)
	if err != nil {
		return retry(delivery.Permanent("render_failed", err))
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE checkout_email_deliveries SET settings=$1 WHERE id=$2 AND status='sending' AND attempts=$3`, string(prepared), job.ID, job.Attempts); err != nil {
		return retry(err)
	}
	if job.InvoiceID != nil {
		if job.link, err = s.customerLink(ctx, cfg, "checkout_email_deliveries", publiclink.CheckoutEmail, job.ID, job.Attempts, job.Nonce, job.LegacyToken, job.TokenHash); err != nil {
			return retry(err)
		}
	}
	rendered, err := s.renderCheckoutEmail(ctx, cfg, job, prepared)
	if err != nil {
		return retry(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE checkout_email_deliveries SET rendered_subject=$1,rendered_html=$2 WHERE id=$3 AND status='sending' AND attempts=$4`, rendered.Subject, publiclink.Mask(rendered.HTML), job.ID, job.Attempts); err != nil {
		return retry(err)
	}
	if ctx.Err() != nil {
		return EmailBatchResult{}, delivery.Release(ctx, s.db, spec, job.ID, job.Attempts)
	}
	msg := mailer.Message{
		To: job.Recipient, ReplyTo: rendered.ReplyTo, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text,
		MessageID: "checkout-" + job.ID, FromName: delivery.SenderName(cfg, job.Business),
	}
	if reminderEvent(job.Event) {
		msg.ListUnsubscribe = UnsubscribeURL(cfg, job.ID)
	}
	status, err := delivery.Send(ctx, cfg, fmt.Sprintf("checkout-%s.html", job.ID), msg)
	if err != nil {
		return retry(err)
	}
	return EmailBatchResult{Sent: 1}, delivery.Finish(ctx, s.db, spec, job.ID, job.Attempts, status)
}

func (s *InvoiceService) renderCheckoutEmail(ctx context.Context, cfg *config.Config, job *checkoutEmailJob, prepared json.RawMessage) (RenderedEmail, error) {
	switch job.Event {
	case "trial_ending":
		var plan string
		var endsAt time.Time
		if err := s.db.QueryRowContext(ctx, `SELECT p.name,s.trial_ends_at FROM checkout_email_deliveries e JOIN subscriptions s ON s.id=e.subscription_id JOIN plans p ON p.id=s.plan_id WHERE e.id=$1`, job.ID).Scan(&plan, &endsAt); err != nil {
			return RenderedEmail{}, err
		}
		return RenderTrialEnding(ctx, cfg, job.Business, job.CustomerName, job.Recipient, prepared, plan, endsAt)
	case "trial_started":
		var snapshot trialEmailSnapshot
		if err := json.Unmarshal(job.Snapshot, &snapshot); err != nil {
			return RenderedEmail{}, delivery.Permanent("render_failed", err)
		}
		if !cfg.AutopayEnabled {
			snapshot.AutoDebitEnabled = false
			snapshot.PaymentMethod = ""
		}
		return RenderTrialStarted(ctx, cfg, job.Business, job.CustomerName, job.Recipient, prepared, snapshot)
	}
	if job.InvoiceID == nil {
		return RenderedEmail{}, delivery.Permanent("render_failed", fmt.Errorf("missing confirmation invoice"))
	}
	inv, err := s.GetDetail(*job.InvoiceID, job.BusinessID)
	if err != nil {
		return RenderedEmail{}, err
	}
	inv.CustomerName = job.CustomerName
	link := job.link
	switch job.Event {
	case "invoice_due":
		overdue := inv.DueDate != nil && !inv.DueDate.After(time.Now())
		return RenderInvoiceEmail(ctx, cfg, KindInvoiceDue, inv, job.Business, job.Recipient, prepared, link, InvoiceRenderOptions{Overdue: overdue})
	case "payment_failed":
		var snapshot struct {
			FailureCode string `json:"failure_code"`
		}
		if err = json.Unmarshal(job.Snapshot, &snapshot); err != nil {
			return RenderedEmail{}, delivery.Permanent("render_failed", err)
		}
		return RenderInvoiceEmail(ctx, cfg, KindPaymentFailed, inv, job.Business, job.Recipient, prepared, link, InvoiceRenderOptions{FailureReason: paymentFailureReason(snapshot.FailureCode)})
	case "payment_succeeded":
		if inv.Status != "paid" {
			return RenderedEmail{}, delivery.Permanent("invoice_not_paid", fmt.Errorf("receipt requires a paid invoice"))
		}
		return RenderInvoiceEmail(ctx, cfg, KindPaymentSuccess, inv, job.Business, job.Recipient, prepared, link, InvoiceRenderOptions{})
	}
	return RenderedEmail{}, delivery.Permanent("render_failed", fmt.Errorf("unknown email event %q", job.Event))
}
