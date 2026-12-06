package billing

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/emailrender/emailrendertest"
)

func TestAppearancePreviewUsesDeliveryTemplates(t *testing.T) {
	renderer := emailrendertest.New(t)
	now := time.Date(2026, 10, 8, 6, 0, 0, 0, time.UTC)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	raw := json.RawMessage(`{"accent_color":"#6345ff","address":"Alamat contoh","footer_note":"Catatan contoh","email_subject":"Tagihan {{invoice_number}} - {{business_name}}","logo_url":"https://temporary.trycloudflare.com/logo.png"}`)
	for kind, template := range map[string]string{"invoice_issued": "invoice-issued", "payment_succeeded": "payment-success"} {
		got, err := PreviewInvoiceAppearance(context.Background(), "Bisnis Contoh", raw, kind, cfg, now)
		if err != nil {
			t.Fatal(err)
		}
		call := renderer.Last(t)
		if call.Type != template {
			t.Fatalf("%s rendered with %s", kind, call.Type)
		}
		if got.LogoWarning == "" || call.Props["brand"].(map[string]any)["logoUrl"] != "" {
			t.Fatal("temporary logo must be omitted with explanation")
		}
		for _, value := range []string{"Alamat contoh", "Catatan contoh", "Add-on Contoh", "#6345ff"} {
			if !strings.Contains(got.HTML, value) {
				t.Fatal("missing preview field", value)
			}
		}
	}
	if _, err := PreviewInvoiceAppearance(context.Background(), "Bisnis", raw, "invalid", cfg, now); err == nil {
		t.Fatal("unsupported preview kind accepted")
	}
}
