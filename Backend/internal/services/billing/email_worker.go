package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"strings"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/mailer"
	"pay-langgan/internal/services/publiclink"
)

// ErrInvoiceNotPending is returned when an invoice email is requested for an
// invoice that is already paid or cancelled.
var ErrInvoiceNotPending = errors.New("invoice is not pending")

func ValidateInvoiceEmailConfig(cfg *config.Config) error {
	if err := validateEmailRendererURL(cfg.EmailRendererURL); err != nil {
		return err
	}
	if cfg.EmailDeliveryMode == "disabled" {
		return nil
	}
	if cfg.EmailDeliveryMode != "preview" && cfg.EmailDeliveryMode != "smtp" {
		return fmt.Errorf("EMAIL_DELIVERY_MODE must be disabled, preview or smtp")
	}
	if cfg.EmailRendererURL == "" {
		return fmt.Errorf("EMAIL_RENDERER_URL is required when EMAIL_DELIVERY_MODE is %s (run npm run email:serve in Frontend)", cfg.EmailDeliveryMode)
	}
	if cfg.EmailDeliveryMode == "preview" {
		return nil
	}
	if _, err := mail.ParseAddress(cfg.MailFrom); err != nil || cfg.SMTPHost == "" {
		return fmt.Errorf("MAIL_FROM and SMTP_HOST must be configured")
	}
	for _, address := range []string{cfg.APIPublicURL, cfg.AppPublicURL} {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Hostname() == "localhost" || net.ParseIP(u.Hostname()) != nil {
			return fmt.Errorf("SMTP delivery requires public HTTPS frontend and backend URLs")
		}
	}
	return nil
}

type invoiceEmailJob struct {
	ID           string          `db:"id"`
	InvoiceID    string          `db:"invoice_id"`
	BusinessID   string          `db:"business_id"`
	CustomerName string          `db:"customer_name"`
	Business     string          `db:"business_name"`
	Recipient    string          `db:"recipient"`
	Settings     json.RawMessage `db:"settings"`
	Nonce        []byte          `db:"token_nonce"`
	LegacyToken  *string         `db:"public_token"`
	TokenHash    *string         `db:"public_token_hash"`
	Attempts     int             `db:"attempts"`
}

// customerLink rebuilds the invoice link of a claimed email and records its
// hash so the link resolves once the email is out.
func (s *InvoiceService) customerLink(ctx context.Context, cfg *config.Config, table, kind, id string, attempts int, nonce []byte, legacy, stored *string) (string, error) {
	token, err := publiclink.Resolve(cfg.JWTSecret, kind, nonce, legacy)
	if err != nil {
		return "", delivery.Permanent("render_failed", err)
	}
	if hash := publiclink.Hash(token); stored == nil || *stored != hash {
		if _, err = s.db.ExecContext(ctx, `UPDATE `+table+` SET public_token_hash=$2 WHERE id=$1 AND status='sending' AND attempts=$3`, id, hash, attempts); err != nil {
			return "", err
		}
	}
	return strings.TrimRight(cfg.APIPublicURL, "/") + "/api/v1/invoice-emails/" + token, nil
}

// EmailBatchResult counts the outcome of one queue batch.
type EmailBatchResult struct {
	Sent      int
	Failed    int
	Cancelled int
}

func (r *EmailBatchResult) add(other EmailBatchResult) {
	r.Sent += other.Sent
	r.Failed += other.Failed
	r.Cancelled += other.Cancelled
}

// RunEmailBatch sends up to 20 due invoice emails.
func (s *InvoiceService) RunEmailBatch(ctx context.Context, cfg *config.Config) (EmailBatchResult, error) {
	var result EmailBatchResult
	if cfg.EmailDeliveryMode == "disabled" {
		return result, nil
	}
	if err := ValidateInvoiceEmailConfig(cfg); err != nil {
		return result, err
	}
	spec := delivery.InvoiceEmails
	if err := delivery.Sweep(ctx, s.db, spec); err != nil {
		return result, err
	}
	if err := delivery.Expire(ctx, s.db, spec, "failed"); err != nil {
		return result, err
	}
	for count := 0; count < cfg.EmailBatchLimit() && ctx.Err() == nil; count++ {
		var job invoiceEmailJob
		ok, err := delivery.Claim(ctx, s.db, spec, "id,invoice_id,business_id,business_name,customer_name,recipient,settings,token_nonce,public_token,public_token_hash,attempts", &job)
		if err != nil || !ok {
			return result, err
		}
		outcome, err := s.deliverInvoiceEmail(ctx, cfg, &job)
		if err != nil {
			return result, err
		}
		result.add(outcome)
	}
	return result, nil
}

func (s *InvoiceService) deliverInvoiceEmail(ctx context.Context, cfg *config.Config, job *invoiceEmailJob) (EmailBatchResult, error) {
	spec := delivery.InvoiceEmails
	retry := func(cause error) (EmailBatchResult, error) {
		_, err := delivery.Retry(ctx, s.db, spec, job.ID, job.Attempts, cause)
		return EmailBatchResult{Failed: 1}, err
	}
	cancel := func(code string) (EmailBatchResult, error) {
		return EmailBatchResult{Cancelled: 1}, delivery.Cancel(ctx, s.db, spec, job.ID, job.Attempts, code)
	}
	inv, err := s.GetDetail(job.InvoiceID, job.BusinessID)
	if err != nil {
		return retry(err)
	}
	if inv.Status != "pending" {
		return cancel("invoice_not_pending")
	}
	if suppressed, err := delivery.Suppressed(ctx, s.db, job.Recipient); err != nil {
		return retry(err)
	} else if suppressed {
		return cancel("recipient_suppressed")
	}
	inv.CustomerName = job.CustomerName
	prepared, _, err := PrepareInvoiceEmailAppearance(job.Settings, cfg)
	if err != nil {
		return retry(delivery.Permanent("render_failed", err))
	}
	// Freeze the exact appearance used by the worker for later previews.
	if _, err = s.db.ExecContext(ctx, `UPDATE invoice_email_deliveries SET settings=$1 WHERE id=$2 AND status='sending' AND attempts=$3`, string(prepared), job.ID, job.Attempts); err != nil {
		return retry(err)
	}
	link, err := s.customerLink(ctx, cfg, "invoice_email_deliveries", publiclink.InvoiceEmail, job.ID, job.Attempts, job.Nonce, job.LegacyToken, job.TokenHash)
	if err != nil {
		return retry(err)
	}
	rendered, err := RenderInvoiceEmail(ctx, cfg, KindInvoiceIssued, inv, job.Business, job.Recipient, prepared, link, InvoiceRenderOptions{})
	if err != nil {
		return retry(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE invoice_email_deliveries SET rendered_subject=$1,rendered_html=$2 WHERE id=$3 AND status='sending' AND attempts=$4`, rendered.Subject, publiclink.Mask(rendered.HTML), job.ID, job.Attempts); err != nil {
		return retry(err)
	}
	if ctx.Err() != nil {
		// Stopping before sending: give the attempt back.
		return EmailBatchResult{}, delivery.Release(ctx, s.db, spec, job.ID, job.Attempts)
	}
	status, err := delivery.Send(ctx, cfg, fmt.Sprintf("invoice-%s.html", job.InvoiceID), mailer.Message{
		To: job.Recipient, ReplyTo: rendered.ReplyTo, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text,
		MessageID: "invoice-" + job.ID, FromName: delivery.SenderName(cfg, job.Business),
	})
	if err != nil {
		return retry(err)
	}
	return EmailBatchResult{Sent: 1}, delivery.Finish(ctx, s.db, spec, job.ID, job.Attempts, status)
}
