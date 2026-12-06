package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
)

type AppearancePreview struct {
	Subject     string `json:"subject"`
	HTML        string `json:"html"`
	LogoWarning string `json:"logo_warning"`
}

func appearanceSampleInvoice(now time.Time) *models.InvoiceDetailResponse {
	end := now.AddDate(0, 1, 0)
	return &models.InvoiceDetailResponse{
		InvoiceListItem: models.InvoiceListItem{InvoiceNumber: "INV-CONTOH-0001", CustomerName: "Pelanggan Contoh", PlanName: "Paket Contoh", Amount: 218500, Status: "pending", CreatedAt: now, DueDate: &now, PeriodStart: &now, PeriodEnd: &end},
		Items: []models.InvoiceItemResponse{
			{Description: "Paket Contoh", Quantity: 1, Subtotal: 200000},
			{Description: "Add-on Contoh", Quantity: 1, Subtotal: 30000},
			{Description: "Coupon CONTOH", Quantity: 1, Subtotal: -11500},
		},
	}
}

// ValidPreviewKind reports whether a preview can be rendered for kind.
func ValidPreviewKind(kind string) bool {
	_, ok := EmailPlaceholders[kind]
	return ok
}

// Render the draft using exactly the same asset preparation and templates as
// the email worker. Sample data never creates an invoice or queues an email.
func PreviewInvoiceAppearance(ctx context.Context, business string, raw json.RawMessage, kind string, cfg *config.Config, now time.Time) (*AppearancePreview, error) {
	if !ValidPreviewKind(kind) {
		return nil, fmt.Errorf("invalid preview kind")
	}
	prepared, warning, err := PrepareInvoiceEmailAppearance(raw, cfg)
	if err != nil {
		return nil, err
	}
	inv := appearanceSampleInvoice(now)
	link := "https://paylanggan.example/invoice-contoh"
	recipient := "pelanggan@contoh.example"
	trialEnd := now.AddDate(0, 0, 14)
	var rendered RenderedEmail
	switch kind {
	case CopyTrialStarted:
		rendered, err = RenderTrialStarted(ctx, cfg, business, inv.CustomerName, recipient, prepared, trialEmailSnapshot{
			Plan: inv.PlanName, Cycle: "monthly", EndsAt: trialEnd, Amount: 200000,
			Items: []models.SubscriptionPreviewItem{{Name: inv.PlanName, Quantity: 1, Subtotal: 200000}},
		})
	case CopyTrialEnding:
		rendered, err = RenderTrialEnding(ctx, cfg, business, inv.CustomerName, recipient, prepared, inv.PlanName, trialEnd)
	default:
		template := map[string]string{CopyInvoiceIssued: KindInvoiceIssued, CopyInvoiceDue: KindInvoiceDue, CopyPaymentSucceeded: KindPaymentSuccess, CopyPaymentFailed: KindPaymentFailed}[kind]
		opts := InvoiceRenderOptions{}
		if kind == CopyPaymentSucceeded {
			inv.Status = "paid"
			inv.PaidAt = &now
		}
		if kind == CopyPaymentFailed {
			opts.FailureReason = paymentFailureReason("card_declined")
		}
		rendered, err = RenderInvoiceEmail(ctx, cfg, template, inv, business, recipient, prepared, link, opts)
	}
	if err != nil {
		return nil, err
	}
	return &AppearancePreview{Subject: rendered.Subject, HTML: rendered.HTML, LogoWarning: warning}, nil
}
