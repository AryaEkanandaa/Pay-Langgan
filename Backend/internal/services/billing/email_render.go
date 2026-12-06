package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/emailrender"
)

// Every customer email (invoice, receipt, payment failure, trial and
// reminders), the dashboard previews and the public invoice page are rendered
// by the React Email service (Frontend/scripts/email-render-server.ts). There
// is no second template system to keep in sync.

type EmailAppearance struct {
	LogoWidth  int    `json:"logo_width"`
	LogoHeight int    `json:"logo_height"`
	Logo       string `json:"logo_url"`
	Color      string `json:"accent_color"`
	Address    string `json:"address"`
	Footer     string `json:"footer_note"`
	Subject    string `json:"email_subject"`
	Message    string `json:"email_message"`
	ReplyTo    string `json:"reply_to"`
	// Emails holds custom text per email kind (see email_copy.go).
	Emails map[string]EmailCopy `json:"emails"`
}

// RenderedEmail is one rendered message. ReplyTo is the business address
// from its appearance settings (empty when missing or invalid).
type RenderedEmail struct {
	Subject string
	HTML    string
	Text    string
	ReplyTo string
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const defaultBrandColor = "#3B4EFF"

func rupiah(n float64) string {
	s := fmt.Sprintf("%.0f", n)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + "Rp " + s
}

// validateEmailRendererURL accepts only a private loopback address.
func validateEmailRendererURL(value string) error { return emailrender.ValidateURL(value) }

func decodeAppearance(raw json.RawMessage, cfg *config.Config) (EmailAppearance, error) {
	var a EmailAppearance
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return a, delivery.Permanent("render_failed", err)
		}
	}
	if !colorPattern.MatchString(a.Color) {
		a.Color = defaultBrandColor
	}
	if !emailLogoAllowed(a.Logo, cfg) {
		a.Logo = ""
	}
	if address, err := mail.ParseAddress(a.ReplyTo); err != nil || address.Address != a.ReplyTo {
		a.ReplyTo = ""
	}
	return a, nil
}

func brandProps(business string, a EmailAppearance) map[string]string {
	return map[string]string{"name": business, "logoUrl": a.Logo, "brandColor": a.Color, "address": a.Address}
}

func oneLine(value string) string { return emailrender.OneLine(value) }

// callRenderer renders one template and attaches the business reply address.
func callRenderer(ctx context.Context, cfg *config.Config, kind string, props map[string]any, replyTo string) (RenderedEmail, error) {
	r, err := emailrender.Call(ctx, cfg, kind, props)
	if err != nil {
		return RenderedEmail{}, err
	}
	return RenderedEmail{Subject: r.Subject, HTML: r.HTML, Text: r.Text, ReplyTo: replyTo}, nil
}

type reactInvoiceItem struct {
	Name      string  `json:"name"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
	Subtotal  float64 `json:"subtotal"`
}

func emailDate(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format(time.RFC3339)
}

func paymentFailureReason(code string) string {
	switch strings.ToLower(code) {
	case "insufficient_funds", "insufficient_balance":
		return "Saldo atau limit kartu tidak mencukupi. Gunakan kartu lain atau hubungi bank penerbit, lalu coba lagi."
	case "expired_card", "card_expired":
		return "Masa berlaku kartu telah habis. Perbarui metode pembayaran dengan kartu yang masih berlaku."
	case "card_declined", "declined", "do_not_honor":
		return "Bank penerbit menolak pembayaran kartu. Hubungi bank penerbit atau gunakan kartu lain, lalu coba lagi."
	default:
		return "Pembayaran kartu belum berhasil. Periksa kartu Anda atau hubungi bank penerbit, lalu coba lagi."
	}
}

func invoiceReactProps(inv *models.InvoiceDetailResponse, business, recipient string, a EmailAppearance, link string) map[string]any {
	items := make([]reactInvoiceItem, 0, len(inv.Items))
	subtotal, discount := float64(0), float64(0)
	for _, item := range inv.Items {
		quantity := item.Quantity
		if quantity < 1 {
			quantity = 1
		}
		unit := item.UnitPrice
		if unit == 0 {
			unit = item.Subtotal / float64(quantity)
		}
		items = append(items, reactInvoiceItem{item.Description, quantity, unit, item.Subtotal})
		if item.Subtotal < 0 {
			discount -= item.Subtotal
		} else {
			subtotal += item.Subtotal
		}
	}
	if len(items) == 0 {
		items = append(items, reactInvoiceItem{inv.PlanName, 1, inv.Amount, inv.Amount})
		subtotal = inv.Amount
	}
	status := inv.Status
	switch status {
	case "paid", "pending", "overdue", "failed", "cancelled", "refunded":
	default:
		status = "pending"
	}
	invoice := map[string]any{
		"number": inv.InvoiceNumber, "status": status,
		"issuedAt": inv.CreatedAt.Format(time.RFC3339), "dueDate": emailDate(inv.DueDate),
		"paidAt": emailDate(inv.PaidAt), "periodStart": emailDate(inv.PeriodStart),
		"periodEnd": emailDate(inv.PeriodEnd), "items": items,
		"subtotal": subtotal, "discountTotal": discount,
		"total": inv.Amount, "currency": "IDR", "url": link,
	}
	if inv.Payment != nil {
		invoice["paymentMethod"] = inv.Payment.Provider
	}
	return map[string]any{
		"brand":      brandProps(business, a),
		"customer":   map[string]string{"name": inv.CustomerName, "email": recipient},
		"invoice":    invoice,
		"footerNote": a.Footer,
	}
}

// Invoice email kinds. invoice-due reuses the invoice template with reminder
// wording; the others map to React templates of the same name.
const (
	KindInvoiceIssued  = "invoice-issued"
	KindInvoiceDue     = "invoice-due"
	KindPaymentSuccess = "payment-success"
	KindPaymentFailed  = "payment-failed"
)

const (
	invoiceDueSubject = "Pengingat invoice {{invoice_number}} - {{business_name}}"
	invoiceDueMessage = "Halo {{customer_name}}, invoice {{invoice_number}} sebesar {{total}} akan jatuh tempo pada {{due_date}}. Silakan lihat rincian dan lanjutkan pembayaran melalui tautan di bawah. Jika Anda baru menyelesaikan pembayaran, tunggu konfirmasi pembayaran dari PayLanggan."
	// A reminder sent after the due date (within the grace period) always
	// uses this text: a business's custom reminder text is written for
	// before the due date ("akan jatuh tempo").
	invoiceOverdueSubject = "Invoice {{invoice_number}} sudah jatuh tempo - {{business_name}}"
	invoiceOverdueMessage = "Halo {{customer_name}}, invoice {{invoice_number}} sebesar {{total}} sudah jatuh tempo pada {{due_date}} dan pembayarannya belum kami terima. Silakan lihat rincian dan lakukan pembayaran melalui tautan di bawah. Jika Anda baru menyelesaikan pembayaran, abaikan email ini dan tunggu konfirmasi pembayaran dari PayLanggan."
)

// InvoiceRenderOptions carries per-kind extras.
type InvoiceRenderOptions struct {
	FailureReason string
	// PublicActions renders the public invoice page (pay and download
	// buttons) instead of an email call to action.
	PublicActions map[string]string
	// Overdue renders an invoice reminder for an invoice already past its
	// due date (KindInvoiceDue only).
	Overdue bool
}

// RenderInvoiceEmail renders an invoice-based email through the React
// renderer. raw is the frozen appearance snapshot of the delivery job.
func RenderInvoiceEmail(ctx context.Context, cfg *config.Config, kind string, inv *models.InvoiceDetailResponse, business, recipient string, raw json.RawMessage, link string, opts InvoiceRenderOptions) (RenderedEmail, error) {
	a, err := decodeAppearance(raw, cfg)
	if err != nil {
		return RenderedEmail{}, err
	}
	template := kind
	props := invoiceReactProps(inv, business, recipient, a, link)
	due := "-"
	if inv.DueDate != nil {
		due = inv.DueDate.Format("02/01/2006")
	}
	values := map[string]string{"business_name": business, "customer_name": inv.CustomerName, "invoice_number": inv.InvoiceNumber, "total": rupiah(inv.Amount), "due_date": due}
	switch kind {
	case KindInvoiceIssued:
		applyCopy(props, a.copyFor(CopyInvoiceIssued), values)
	case KindInvoiceDue:
		template = KindInvoiceIssued
		c := a.copyFor(CopyInvoiceDue)
		if opts.Overdue {
			c = EmailCopy{Subject: invoiceOverdueSubject, Message: invoiceOverdueMessage}
		}
		if c.Subject == "" {
			c.Subject = invoiceDueSubject
		}
		if c.Message == "" {
			c.Message = invoiceDueMessage
		}
		applyCopy(props, c, values)
	case KindPaymentFailed:
		reason := opts.FailureReason
		if reason == "" {
			reason = paymentFailureReason("")
		}
		props["failureReason"] = reason
		props["actionUrl"] = link
		values["failure_reason"] = reason
		applyCopy(props, a.copyFor(CopyPaymentFailed), values)
	case KindPaymentSuccess:
		applyCopy(props, a.copyFor(CopyPaymentSucceeded), values)
	default:
		return RenderedEmail{}, delivery.Permanent("render_failed", fmt.Errorf("unknown invoice email kind %q", kind))
	}
	if opts.PublicActions != nil {
		props["publicActions"] = opts.PublicActions
	}
	return callRenderer(ctx, cfg, template, props, a.ReplyTo)
}

// RenderTrialStarted renders the trial confirmation from its queued snapshot.
func RenderTrialStarted(ctx context.Context, cfg *config.Config, business, customer, recipient string, raw json.RawMessage, snapshot trialEmailSnapshot) (RenderedEmail, error) {
	a, err := decodeAppearance(raw, cfg)
	if err != nil {
		return RenderedEmail{}, err
	}
	cycle := snapshot.Cycle
	if cycle != "yearly" {
		cycle = "monthly"
	}
	items := make([]map[string]any, 0, len(snapshot.Items))
	for _, item := range snapshot.Items {
		items = append(items, map[string]any{"name": item.Name, "quantity": item.Quantity, "subtotal": item.Subtotal})
	}
	props := map[string]any{
		"brand":    brandProps(business, a),
		"customer": map[string]string{"name": customer, "email": recipient},
		"trial": map[string]any{"plan": snapshot.Plan, "endsAt": snapshot.EndsAt.Format(time.RFC3339), "billingCycle": cycle,
			"amount": snapshot.Amount, "items": items, "autoDebitEnabled": snapshot.AutoDebitEnabled, "paymentMethod": snapshot.PaymentMethod},
		"footerNote": a.Footer,
	}
	applyCopy(props, a.copyFor(CopyTrialStarted), map[string]string{"business_name": business, "customer_name": customer, "plan": snapshot.Plan, "trial_end": copyDate(snapshot.EndsAt)})
	return callRenderer(ctx, cfg, "trial-started", props, a.ReplyTo)
}

// RenderTrialEnding renders the reminder sent before a trial ends.
func RenderTrialEnding(ctx context.Context, cfg *config.Config, business, customer, recipient string, raw json.RawMessage, plan string, endsAt time.Time) (RenderedEmail, error) {
	a, err := decodeAppearance(raw, cfg)
	if err != nil {
		return RenderedEmail{}, err
	}
	props := map[string]any{
		"brand":      brandProps(business, a),
		"customer":   map[string]string{"name": customer, "email": recipient},
		"trial":      map[string]any{"plan": plan, "endsAt": endsAt.Format(time.RFC3339)},
		"footerNote": a.Footer,
	}
	applyCopy(props, a.copyFor(CopyTrialEnding), map[string]string{"business_name": business, "customer_name": customer, "plan": plan, "trial_end": copyDate(endsAt)})
	return callRenderer(ctx, cfg, "trial-ending", props, a.ReplyTo)
}

// EmailBrand returns the renderer brand of a business from its stored
// invoice appearance (meta.invoice); invalid values fall back to defaults.
func EmailBrand(cfg *config.Config, business string, raw json.RawMessage) map[string]string {
	a, err := decodeAppearance(raw, cfg)
	if err != nil {
		a = EmailAppearance{Color: defaultBrandColor}
	}
	return brandProps(business, a)
}
