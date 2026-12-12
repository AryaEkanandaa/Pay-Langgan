package platformadmin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/secretvault"
	"pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/platformgateway"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PLATFORM_BILLING_INTEGRATION=1. The Super Admin saves
// PayLanggan's Xendit key on the platform pool; the worker pool (API and
// worker billing) reads it, keeps accepting the replaced webhook token for a
// while, and goes back to .env when the key is removed.
func TestPlatformGatewayPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	owner, db := testDBs(t)
	seed(t, owner)
	var schema string
	if err := owner.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	conn, err := sqlx.Connect("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_worker'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	worker := &database.DB{DB: conn}
	vault, err := secretvault.New(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))), 1, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	env, err := provider.NewXenditProvider("xnd_development_env", "env-token", "https://api.xendit.co", false)
	if err != nil {
		t.Fatal(err)
	}
	resolver := platformgateway.NewResolver(worker, vault, env, "https://api.xendit.co", false)
	if !resolver.VerifyCallbackToken("env-token") {
		t.Fatal("without a saved key the .env token is used")
	}

	codes := map[string]bool{}
	confirm := func(_ context.Context, userID, code string) error {
		if userID != superOne || code != "123456" || codes[code+userID] {
			return errors.New("kode salah")
		}
		return nil
	}
	svc := platformgateway.NewService(db, vault, confirm, "https://api.example.invalid/", true, false, resolver.Invalidate)
	check := payment.CredentialsVerified
	svc.SetCredentialVerifier(func(context.Context, payment.BusinessGatewayInput) payment.CredentialCheck { return check })

	summary, err := svc.Summary(ctx)
	if err != nil || summary.Source != "env" || summary.WebhookURL != "https://api.example.invalid/api/v1/webhooks/xendit/platform-payment-sessions" {
		t.Fatalf("summary before saving: %+v %v", summary, err)
	}
	input := platformgateway.Input{Environment: "sandbox", SecretKey: "xnd_development_one1", CallbackToken: "token-one", TOTPCode: "123456"}
	if _, err = svc.Save(ctx, platformgateway.Input{Environment: "production", SecretKey: input.SecretKey, CallbackToken: "x", TOTPCode: "123456"}, superOne); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("sandbox key saved as production: %v", err)
	}
	if _, err = svc.Save(ctx, platformgateway.Input{Environment: "sandbox", SecretKey: input.SecretKey, CallbackToken: "x", TOTPCode: "000000"}, superOne); err == nil {
		t.Fatal("wrong TOTP code accepted")
	}
	check = payment.CredentialsRejected
	var rejected *payment.ErrCredentialsRejected
	if _, err = svc.Save(ctx, input, superOne); !errors.As(err, &rejected) {
		t.Fatalf("key refused by Xendit saved: %v", err)
	}
	check = payment.CredentialsVerified
	summary, err = svc.Save(ctx, input, superOne)
	if err != nil || summary.Source != "database" || summary.KeyHint != "one1" || summary.Status != "verified" || summary.UpdatedByName != "Super Satu" {
		t.Fatalf("saved: %+v %v", summary, err)
	}
	var stored []byte
	if err = owner.Get(&stored, `SELECT encrypted_credentials FROM platform_payment_gateway`); err != nil || strings.Contains(string(stored), "xnd_development") {
		t.Fatalf("key stored in plain text: %v", err)
	}
	if !resolver.VerifyCallbackToken("token-one") || resolver.VerifyCallbackToken("env-token") {
		t.Fatal("worker pool does not use the saved key")
	}

	check = payment.CredentialsUnchecked
	summary, err = svc.Save(ctx, platformgateway.Input{Environment: "sandbox", SecretKey: "xnd_development_two2", CallbackToken: "token-two", TOTPCode: "123456"}, superOne)
	if err != nil || summary.Status != "unchecked" || summary.PreviousUntil == nil || summary.PreviousUntil.Before(time.Now().Add(6*24*time.Hour)) {
		t.Fatalf("replaced: %+v %v", summary, err)
	}
	if !resolver.VerifyCallbackToken("token-two") || !resolver.VerifyCallbackToken("token-one") {
		t.Fatal("the replaced token is refused during the grace period")
	}

	var emails, audits int
	_ = owner.Get(&emails, `SELECT COUNT(*) FROM platform_email_deliveries WHERE kind='gateway_changed' AND business_id IS NULL`)
	_ = owner.Get(&audits, `SELECT COUNT(*) FROM platform_audit_logs WHERE action='update_platform_gateway'`)
	if emails != 4 || audits != 2 {
		t.Fatalf("emails %d (2 super admins x 2 saves), audits %d", emails, audits)
	}
	var audited string
	_ = owner.Get(&audited, `SELECT new_value::text FROM platform_audit_logs WHERE action='update_platform_gateway' ORDER BY created_at DESC LIMIT 1`)
	if strings.Contains(audited, "token") || strings.Contains(audited, "xnd_") {
		t.Fatalf("audit holds a secret: %s", audited)
	}

	if _, err = svc.Remove(ctx, "000000", superOne); err == nil {
		t.Fatal("removed without a valid TOTP code")
	}
	summary, err = svc.Remove(ctx, "123456", superOne)
	if err != nil || summary.Source != "env" {
		t.Fatalf("removed: %+v %v", summary, err)
	}
	if !resolver.VerifyCallbackToken("env-token") || resolver.VerifyCallbackToken("token-two") {
		t.Fatal("after removing, .env is used again")
	}
	if _, err = svc.Remove(ctx, "123456", superOne); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("second remove: %v", err)
	}

	// The tenant role cannot read the key at all.
	tenantConn, err := sqlx.Connect("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_tenant -c app.business_id=%s'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, bizOne))
	if err != nil {
		t.Fatal(err)
	}
	defer tenantConn.Close()
	var n int
	if err = tenantConn.Get(&n, `SELECT COUNT(*) FROM platform_payment_gateway`); !isPermissionDenied(err) {
		t.Fatalf("tenant read the platform key: %v", err)
	}
}
