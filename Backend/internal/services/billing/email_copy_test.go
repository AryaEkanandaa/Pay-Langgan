package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/emailrender/emailrendertest"
)

func TestValidateEmailCopy(t *testing.T) {
	ok := []map[string]any{
		nil,
		{"email_subject": "Tagihan {{invoice_number}}", "email_message": "Halo {{customer_name}}"},
		{"emails": map[string]any{
			"payment_failed": map[string]any{"subject": "Gagal {{invoice_number}}", "message": "{{failure_reason}}"},
			"trial_ending":   map[string]any{"subject": "Trial {{plan}} berakhir {{trial_end}}", "message": ""},
			"invoice_due":    map[string]any{},
		}},
		{"emails": map[string]any{"invoice_issued": map[string]any{"message": "Kode {{ bukan placeholder"}}},
	}
	for _, settings := range ok {
		if err := ValidateEmailCopy(settings); err != nil {
			t.Fatalf("%v rejected: %v", settings, err)
		}
	}
	bad := map[string]map[string]any{
		"unknown placeholder":     {"emails": map[string]any{"trial_started": map[string]any{"subject": "{{invoice_number}}"}}},
		"legacy placeholder":      {"email_subject": "{{plan}}"},
		"failure reason on issue": {"emails": map[string]any{"invoice_issued": map[string]any{"message": "{{failure_reason}}"}}},
		"multi-line subject":      {"emails": map[string]any{"invoice_due": map[string]any{"subject": "a\nb"}}},
		"long subject":            {"emails": map[string]any{"invoice_due": map[string]any{"subject": strings.Repeat("a", 151)}}},
		"long message":            {"emails": map[string]any{"invoice_due": map[string]any{"message": strings.Repeat("é", 1001)}}},
		"unknown kind":            {"emails": map[string]any{"welcome": map[string]any{}}},
		"unknown field":           {"emails": map[string]any{"invoice_due": map[string]any{"body": "x"}}},
		"non-text":                {"emails": map[string]any{"invoice_due": map[string]any{"subject": 5}}},
		"emails not object":       {"emails": "x"},
	}
	for name, settings := range bad {
		var copyErr *EmailCopyError
		if err := ValidateEmailCopy(settings); !errors.As(err, &copyErr) || copyErr.Message == "" {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	if err := ValidateEmailCopy(map[string]any{"emails": map[string]any{"invoice_due": map[string]any{"message": strings.Repeat("é", 1000)}}}); err != nil {
		t.Fatal("1000 characters must be allowed:", err)
	}
}

func TestEmailCopyPerKind(t *testing.T) {
	renderer := emailrendertest.New(t)
	now := time.Date(2026, 10, 8, 6, 0, 0, 0, time.UTC)
	cfg := &config.Config{EmailRendererURL: renderer.URL}
	raw := json.RawMessage(`{"email_subject":"Lama {{invoice_number}}","email_message":"Pesan lama","emails":{
		"invoice_due":{"subject":"Ingat {{invoice_number}} {{due_date}}","message":""},
		"payment_succeeded":{"subject":"Lunas {{total}}","message":"Terima kasih {{customer_name}}"},
		"payment_failed":{"subject":"","message":"Gagal: {{failure_reason}}"},
		"trial_started":{"subject":"Trial {{plan}} sampai {{trial_end}}","message":"Halo {{customer_name}} dari {{business_name}}"},
		"trial_ending":{"subject":"","message":""}}}`)
	want := map[string][2]string{
		// kind: subjectOverride, messageOverride ("" = not set)
		"invoice_issued":    {"Lama INV-CONTOH-0001", "Pesan lama"},
		"invoice_due":       {"Ingat INV-CONTOH-0001 08/10/2026", "akan jatuh tempo"},
		"payment_succeeded": {"Lunas Rp 218.500", "Terima kasih Pelanggan Contoh"},
		"payment_failed":    {"", "Gagal: Bank penerbit menolak"},
		"trial_started":     {"Trial Paket Contoh sampai 22/10/2026", "Halo Pelanggan Contoh dari Bisnis Contoh"},
		"trial_ending":      {"", ""},
	}
	for _, kind := range EmailCopyKinds {
		if _, err := PreviewInvoiceAppearance(context.Background(), "Bisnis Contoh", raw, kind, cfg, now); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		props := renderer.Last(t).Props
		subject, _ := props["subjectOverride"].(string)
		message, _ := props["messageOverride"].(string)
		if subject != want[kind][0] {
			t.Fatalf("%s subject = %q, want %q", kind, subject, want[kind][0])
		}
		if (want[kind][1] == "") != (message == "") || !strings.Contains(message, want[kind][1]) {
			t.Fatalf("%s message = %q, want %q", kind, message, want[kind][1])
		}
	}
	// A new per-kind value wins over the older invoice fields.
	raw = json.RawMessage(`{"email_subject":"Lama","emails":{"invoice_issued":{"subject":"Baru {{business_name}}"}}}`)
	if _, err := PreviewInvoiceAppearance(context.Background(), "Bisnis", raw, "invoice_issued", cfg, now); err != nil {
		t.Fatal(err)
	}
	if got := renderer.Last(t).Props["subjectOverride"]; got != "Baru Bisnis" {
		t.Fatalf("subject = %v", got)
	}
}
