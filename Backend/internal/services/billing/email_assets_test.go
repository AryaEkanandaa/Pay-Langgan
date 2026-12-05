package billing

import (
	"encoding/json"
	"testing"

	"pay-langgan/internal/config"
)

func preparedLogo(t *testing.T, raw json.RawMessage, cfg *config.Config) (string, string) {
	t.Helper()
	prepared, warning, err := PrepareInvoiceEmailAppearance(raw, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var a EmailAppearance
	if err = json.Unmarshal(prepared, &a); err != nil {
		t.Fatal(err)
	}
	return a.Logo, warning
}

func TestPrepareAppearanceNeverStoresLegacyLogos(t *testing.T) {
	cfg := &config.Config{PublicAssetURL: "https://assets.paylanggan.example"}
	logo, warning := preparedLogo(t, json.RawMessage(`{"logo_url":"data:image/png;base64,AA==","footer_note":"Saved"}`), cfg)
	if logo != "" || warning != logoWarningLegacy {
		t.Fatalf("legacy logo: %q %q", logo, warning)
	}
	logo, warning = preparedLogo(t, json.RawMessage(`{"logo_url":"https://assets.paylanggan.example/logos/b/abc.png"}`), cfg)
	if logo != "https://assets.paylanggan.example/logos/b/abc.png" || warning != "" {
		t.Fatalf("stored logo: %q %q", logo, warning)
	}
	logo, warning = preparedLogo(t, json.RawMessage(`{"logo_url":"http://cdn.example/logo.png"}`), cfg)
	if logo != "" || warning != logoWarningURL {
		t.Fatalf("http logo: %q %q", logo, warning)
	}
	raw := json.RawMessage(`{"footer_note":"x"}`)
	if prepared, warning, err := PrepareInvoiceEmailAppearance(raw, cfg); err != nil || warning != "" || string(prepared) != string(raw) {
		t.Fatal("appearance without logo must be unchanged")
	}
}

func TestLocalAssetsOnlyInPreviewMode(t *testing.T) {
	value := "http://localhost:8080/public-assets/logos/b/abc.png"
	cfg := &config.Config{PublicAssetURL: "http://localhost:8080/public-assets", EmailDeliveryMode: "preview"}
	if !emailLogoAllowed(value, cfg) {
		t.Fatal("local asset rejected in preview mode")
	}
	cfg.EmailDeliveryMode = "smtp"
	if emailLogoAllowed(value, cfg) {
		t.Fatal("local asset accepted for real emails")
	}
	cfg.EmailDeliveryMode = "preview"
	if emailLogoAllowed("http://localhost:8080/other/abc.png", cfg) {
		t.Fatal("asset outside PUBLIC_ASSET_URL accepted")
	}
}

func TestInvoiceEmailRejectsUnsafeLogoURLs(t *testing.T) {
	for _, value := range []string{"", "data:image/png;base64,AA==", "/logo.png", "http://public.example/logo.png", "https://localhost/logo.png", "https://127.0.0.1/logo.png", "https://192.168.1.2/logo.jpg", "https://demo.trycloudflare.com/logo.png", "https://cdn.example/logo.svg", "https://cdn.example/logo.webp", "https://user:pass@cdn.example/logo.png"} {
		if ValidEmailLogoURL(value) {
			t.Errorf("unsafe logo accepted: %s", value)
		}
	}
	for _, value := range []string{"https://cdn.example/logo.png", "https://cdn.example/logo.jpg", "https://cdn.example/logo.jpeg"} {
		if !ValidEmailLogoURL(value) {
			t.Errorf("valid logo rejected: %s", value)
		}
	}
}
