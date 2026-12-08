package identity

import (
	"testing"

	"pay-langgan/internal/models"
)

func TestKeepLogo(t *testing.T) {
	stored := models.JSONMap{"invoice": map[string]interface{}{"logo_url": "https://assets.example/logos/b/a.png", "logo_width": float64(300), "logo_height": float64(100)}}
	// Unchanged logo keeps its stored size even when the client drops it.
	next := models.JSONMap{"invoice": map[string]interface{}{"logo_url": "https://assets.example/logos/b/a.png", "footer_note": "x"}}
	if err := KeepInvoiceLogo(stored, next); err != nil || next["invoice"].(map[string]interface{})["logo_width"] != float64(300) {
		t.Fatalf("unchanged logo: %v %v", next, err)
	}
	// A legacy data: logo may be re-sent unchanged until the runner moves it.
	legacy := models.JSONMap{"invoice": map[string]interface{}{"logo_url": "data:image/png;base64,AA=="}}
	if err := KeepInvoiceLogo(legacy, models.JSONMap{"invoice": map[string]interface{}{"logo_url": "data:image/png;base64,AA=="}}); err != nil {
		t.Fatal("unchanged legacy logo rejected", err)
	}
	for _, value := range []string{"data:image/png;base64,BB==", "http://cdn.example/logo.png", "https://cdn.example/logo.svg"} {
		if err := KeepInvoiceLogo(stored, models.JSONMap{"invoice": map[string]interface{}{"logo_url": value}}); err != ErrInvalidLogoURL {
			t.Errorf("%s accepted: %v", value, err)
		}
	}
	pasted := models.JSONMap{"invoice": map[string]interface{}{"logo_url": "https://cdn.example/logo.png", "logo_width": float64(999)}}
	if err := KeepInvoiceLogo(stored, pasted); err != nil {
		t.Fatal(err)
	}
	if _, ok := pasted["invoice"].(map[string]interface{})["logo_width"]; ok {
		t.Fatal("size of a pasted URL must not be trusted")
	}
	if err := KeepInvoiceLogo(stored, models.JSONMap{"invoice": map[string]interface{}{"logo_url": ""}}); err != nil {
		t.Fatal("removing the logo rejected", err)
	}
	if err := KeepInvoiceLogo(stored, models.JSONMap{"name": "x"}); err != nil {
		t.Fatal("meta without invoice settings rejected", err)
	}
}
