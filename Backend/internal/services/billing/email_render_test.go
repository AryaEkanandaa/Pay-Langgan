package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/emailrender/emailrendertest"
)

func sampleInvoice() *models.InvoiceDetailResponse {
	now := time.Date(2026, 10, 15, 8, 0, 0, 0, time.FixedZone("WITA", 8*3600))
	due := now.AddDate(0, 0, 7)
	return &models.InvoiceDetailResponse{
		InvoiceListItem: models.InvoiceListItem{InvoiceNumber: "INV-1", CustomerName: "Arya", Amount: 218500, Status: "pending", CreatedAt: now, DueDate: &due},
		Items:           []models.InvoiceItemResponse{{Description: "Paket", Quantity: 1, UnitPrice: 230000, Subtotal: 230000}, {Description: "Kupon", Quantity: 1, UnitPrice: -11500, Subtotal: -11500}},
	}
}

func TestRenderInvoiceEmailMapsInvoiceAndAppearance(t *testing.T) {
	renderer := emailrendertest.New(t)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	raw := json.RawMessage(`{"email_subject":"Tagihan {{invoice_number}} - {{business_name}}","email_message":"Halo {{customer_name}}, total {{total}}","reply_to":"bantuan@kelana.example","accent_color":"#3B4EFF","logo_url":"data:image/png;base64,AA=="}`)
	got, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceIssued, sampleInvoice(), "Kelana", "arya@example.com", raw, "https://paylanggan.example/invoice/1", InvoiceRenderOptions{})
	if err != nil || got.Subject != "Tagihan INV-1 - Kelana" || got.ReplyTo != "bantuan@kelana.example" || got.Text != "teks invoice-issued" {
		t.Fatalf("rendered: %+v %v", got, err)
	}
	call := renderer.Last(t)
	invoice := call.Props["invoice"].(map[string]any)
	if call.Type != "invoice-issued" || invoice["total"] != float64(218500) || len(invoice["items"].([]any)) != 2 || invoice["discountTotal"] != float64(11500) {
		t.Fatalf("invoice data was lost: %#v", call)
	}
	if call.Props["messageOverride"] != "Halo Arya, total Rp 218.500" {
		t.Fatalf("message placeholders: %#v", call.Props["messageOverride"])
	}
	if brand := call.Props["brand"].(map[string]any); brand["logoUrl"] != "" || brand["name"] != "Kelana" {
		t.Fatalf("a data: logo must never reach the renderer: %#v", brand)
	}
}

func TestRenderInvoiceEmailKinds(t *testing.T) {
	renderer := emailrendertest.New(t)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	link := "https://paylanggan.example/invoice/1"
	if _, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceDue, sampleInvoice(), "Kelana", "a@example.com", nil, link, InvoiceRenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if call := renderer.Last(t); call.Type != "invoice-issued" || call.Props["subjectOverride"] != "Pengingat invoice INV-1 - Kelana" {
		t.Fatalf("due reminder: %#v", call)
	}
	if _, err := RenderInvoiceEmail(context.Background(), cfg, KindPaymentFailed, sampleInvoice(), "Kelana", "a@example.com", nil, link, InvoiceRenderOptions{FailureReason: paymentFailureReason("expired_card")}); err != nil {
		t.Fatal(err)
	}
	if call := renderer.Last(t); call.Type != "payment-failed" || call.Props["actionUrl"] != link || call.Props["failureReason"] != paymentFailureReason("expired_card") {
		t.Fatalf("payment failed: %#v", call)
	}
	actions := map[string]string{"downloadPath": "/download"}
	if _, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceIssued, sampleInvoice(), "Kelana", "a@example.com", nil, "", InvoiceRenderOptions{PublicActions: actions}); err != nil {
		t.Fatal(err)
	}
	if call := renderer.Last(t); call.Props["publicActions"].(map[string]any)["downloadPath"] != "/download" {
		t.Fatalf("public actions: %#v", call)
	}
	if _, err := RenderInvoiceEmail(context.Background(), cfg, "unknown", sampleInvoice(), "Kelana", "a@example.com", nil, link, InvoiceRenderOptions{}); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestRendererErrorsAreClassified(t *testing.T) {
	inv := sampleInvoice()
	// Not reachable: retried.
	cfg := &config.Config{EmailRendererURL: "http://127.0.0.1:1"}
	_, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceIssued, inv, "Kelana", "a@example.com", nil, "", InvoiceRenderOptions{})
	if code, permanent := delivery.Classify(err); code != "renderer_unavailable" || permanent {
		t.Fatalf("unreachable renderer: %s %v %v", code, permanent, err)
	}
	// Not configured: retried, never a silent fallback template.
	_, err = RenderInvoiceEmail(context.Background(), &config.Config{}, KindInvoiceIssued, inv, "Kelana", "a@example.com", nil, "", InvoiceRenderOptions{})
	if code, _ := delivery.Classify(err); code != "renderer_unavailable" {
		t.Fatalf("missing renderer: %v", err)
	}
	renderer := emailrendertest.New(t)
	cfg = &config.Config{EmailRendererURL: renderer.URL}
	renderer.SetStatus(http.StatusUnprocessableEntity)
	_, err = RenderInvoiceEmail(context.Background(), cfg, KindInvoiceIssued, inv, "Kelana", "a@example.com", nil, "", InvoiceRenderOptions{})
	if code, permanent := delivery.Classify(err); code != "render_failed" || !permanent {
		t.Fatalf("rejected data: %s %v", code, permanent)
	}
	renderer.SetStatus(http.StatusInternalServerError)
	_, err = RenderInvoiceEmail(context.Background(), cfg, KindInvoiceIssued, inv, "Kelana", "a@example.com", nil, "", InvoiceRenderOptions{})
	if code, permanent := delivery.Classify(err); code != "renderer_unavailable" || permanent {
		t.Fatalf("server error: %s %v", code, permanent)
	}
	if err = validateEmailRendererURL("https://external.example"); err == nil {
		t.Fatal("external renderer URL accepted")
	}
}

func TestRenderTrialEmails(t *testing.T) {
	renderer := emailrendertest.New(t)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	ends := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if _, err := RenderTrialEnding(context.Background(), cfg, "Kelana", "Arya", "a@example.com", nil, "Pro", ends); err != nil {
		t.Fatal(err)
	}
	call := renderer.Last(t)
	trial := call.Props["trial"].(map[string]any)
	if call.Type != "trial-ending" || trial["plan"] != "Pro" || trial["endsAt"] != "2026-11-01T00:00:00Z" {
		t.Fatalf("trial ending: %#v", call)
	}
	snapshot := trialEmailSnapshot{Plan: "Pro", EndsAt: ends, Cycle: "weekly", Amount: 100000}
	if _, err := RenderTrialStarted(context.Background(), cfg, "Kelana", "Arya", "a@example.com", nil, snapshot); err != nil {
		t.Fatal(err)
	}
	if trial := renderer.Last(t).Props["trial"].(map[string]any); trial["billingCycle"] != "monthly" {
		t.Fatalf("unknown cycle must fall back to monthly: %#v", trial)
	}
}

func TestRenderOverdueReminderUsesOverdueText(t *testing.T) {
	renderer := emailrendertest.New(t)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	// A custom reminder text is written for before the due date.
	raw := json.RawMessage(`{"emails":{"invoice_due":{"subject":"Segera bayar {{invoice_number}}","message":"Invoice akan jatuh tempo {{due_date}}"}}}`)
	link := "https://paylanggan.example/invoice/1"
	if _, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceDue, sampleInvoice(), "Kelana", "a@example.com", raw, link, InvoiceRenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if call := renderer.Last(t); call.Props["subjectOverride"] != "Segera bayar INV-1" {
		t.Fatalf("custom reminder before the due date: %#v", call.Props["subjectOverride"])
	}
	if _, err := RenderInvoiceEmail(context.Background(), cfg, KindInvoiceDue, sampleInvoice(), "Kelana", "a@example.com", raw, link, InvoiceRenderOptions{Overdue: true}); err != nil {
		t.Fatal(err)
	}
	call := renderer.Last(t)
	message, _ := call.Props["messageOverride"].(string)
	if call.Props["subjectOverride"] != "Invoice INV-1 sudah jatuh tempo - Kelana" || !strings.Contains(message, "sudah jatuh tempo pada 22/10/2026") ||
		strings.Contains(message, "akan jatuh tempo") || !strings.Contains(message, "Rp 218.500") {
		t.Fatalf("overdue reminder: %#v / %q", call.Props["subjectOverride"], message)
	}
}
