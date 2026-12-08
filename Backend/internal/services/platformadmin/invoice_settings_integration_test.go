package platformadmin

import (
	"context"
	"errors"
	"os"
	"testing"

	"pay-langgan/internal/models"
	"pay-langgan/internal/services/branding"
	"pay-langgan/internal/utils"
)

// Run with PLATFORM_BILLING_INTEGRATION=1. The Super Admin edits
// PayLanggan's invoice identity on the platform pool, and the printed copy of
// a platform invoice carries it with the business as the buyer.
func TestPlatformInvoiceSettingsPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	if _, err := owner.Exec(`UPDATE businesses SET meta='{"invoice":{"address":"Jl. Satu 1","tax_id":"01.234"}}' WHERE id=$1`, bizOne); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := NewService(db, nil)

	seller, err := svc.InvoiceSettings(ctx)
	if err != nil || seller.Name != "PayLanggan" {
		t.Fatalf("default seller: %+v %v", seller, err)
	}
	saved, err := svc.UpdateInvoiceSettings(ctx, InvoiceSettingsInput{Name: " PT PayLanggan ", Meta: models.JSONMap{"invoice": map[string]interface{}{
		"address": "Jl. Platform 9", "tax_id": "99.888", "layout": "modern",
		"emails": map[string]interface{}{"invoice_issued": map[string]interface{}{"subject": "x"}}, "auto_send": true,
	}}}, superOne)
	if err != nil {
		t.Fatal(err)
	}
	invoice := saved.Meta["invoice"].(map[string]interface{})
	if saved.Name != "PT PayLanggan" || invoice["address"] != "Jl. Platform 9" || invoice["emails"] != nil || invoice["auto_send"] != nil {
		t.Fatalf("saved seller: %+v", saved)
	}
	if _, err = svc.UpdateInvoiceSettings(ctx, InvoiceSettingsInput{Name: "X", Meta: models.JSONMap{"invoice": map[string]interface{}{"logo_url": "data:image/png;base64,AA=="}}}, superOne); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("embedded logo accepted: %v", err)
	}
	if _, err = svc.UpdateInvoiceSettings(ctx, InvoiceSettingsInput{Name: "  ", Meta: models.JSONMap{"invoice": map[string]interface{}{}}}, superOne); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("empty name accepted: %v", err)
	}

	if err = svc.SetPlatformLogo(ctx, branding.Logo{URL: "https://cdn.example.invalid/logos/x.png", Width: 300, Height: 100}, superOne); err != nil {
		t.Fatal(err)
	}
	// Saving the same logo URL keeps its size; the logo upload owns it.
	if _, err = svc.UpdateInvoiceSettings(ctx, InvoiceSettingsInput{Name: "PT PayLanggan", Meta: models.JSONMap{"invoice": map[string]interface{}{"logo_url": "https://cdn.example.invalid/logos/x.png"}}}, superOne); err != nil {
		t.Fatal(err)
	}
	seller, _ = svc.InvoiceSettings(ctx)
	if seller.Meta["invoice"].(map[string]interface{})["logo_width"] != float64(300) {
		t.Fatalf("logo size dropped: %+v", seller.Meta)
	}
	if err = svc.RemovePlatformLogo(ctx, superOne); err != nil {
		t.Fatal(err)
	}
	seller, _ = svc.InvoiceSettings(ctx)
	if _, ok := seller.Meta["invoice"].(map[string]interface{})["logo_url"]; ok {
		t.Fatalf("logo not removed: %+v", seller.Meta)
	}
	var actions []string
	if err = owner.Select(&actions, `SELECT action FROM platform_audit_logs WHERE entity_type='platform_settings' ORDER BY created_at,id`); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 4 {
		t.Fatalf("audit: %v", actions)
	}

	doc, err := svc.PlatformInvoiceDocument(ctx, invOne)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Seller.Name != "PT PayLanggan" || doc.Invoice.BusinessName != "Toko Satu" || doc.Invoice.BusinessEmail != "ani@example.invalid" ||
		doc.Invoice.BusinessAddress != "Jl. Satu 1" || doc.Invoice.BusinessTaxID != "01.234" || doc.Invoice.PlanName == "" {
		t.Fatalf("document: %+v %+v", doc.Seller, doc.Invoice)
	}
	if _, err = svc.PlatformInvoiceDocument(ctx, "00000000-0000-4000-8000-00000000ffff"); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("missing invoice: %v", err)
	}
}
