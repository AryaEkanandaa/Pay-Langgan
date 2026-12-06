package config

import (
	"strings"
	"testing"
)

func validProductionConfig() *Config {
	return &Config{
		AppEnv: "production", JWTSecret: strings.Repeat("x", 40), PaymentCredentialEncryptionKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", PaymentCredentialKeyVersion: 1,
		RLSTenantDBUser: "u", RLSTenantDBPassword: "p", RLSIdentityDBUser: "u", RLSIdentityDBPassword: "p",
		RLSResolverDBUser: "u", RLSResolverDBPassword: "p", RLSWorkerDBUser: "u", RLSWorkerDBPassword: "p",
		RLSPlatformDBUser: "u", RLSPlatformDBPassword: "p",
		AppPublicURL: "https://app.example.com", APIPublicURL: "https://api.example.com",
		EmailDeliveryMode: "smtp", EmailRendererURL: "http://127.0.0.1:3101", DBHost: "localhost", DBSSLMode: "disable",
		AssetStorage: "s3", S3Endpoint: "s3.example.com", S3Bucket: "assets", S3AccessKeyID: "a", S3SecretAccessKey: "s",
		PublicAssetURL:          "https://assets.example.com",
		TenantPools:             DefaultTenantPools,
		MidtransTrialAuthAmount: DefaultMidtransTrialAuthAmount,
	}
}

func TestValidateRequiresRendererAndS3InProduction(t *testing.T) {
	cfg := validProductionConfig()
	cfg.EmailRendererURL = ""
	cfg.AssetStorage = "local"
	_, err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "EMAIL_RENDERER_URL") || !strings.Contains(err.Error(), "ASSET_STORAGE must be s3") {
		t.Fatalf("expected renderer and storage errors, got %v", err)
	}
}

func TestValidateAcceptsCompleteProductionConfig(t *testing.T) {
	warnings, err := validProductionConfig().Validate()
	if err != nil || len(warnings) != 0 {
		t.Fatalf("unexpected result: %v %v", warnings, err)
	}
}

func TestValidateRejectsDefaultSecretInProduction(t *testing.T) {
	cfg := validProductionConfig()
	cfg.JWTSecret = "change_this_secret"
	if _, err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected JWT_SECRET error, got %v", err)
	}
}

func TestValidateOnlyWarnsOutsideProduction(t *testing.T) {
	cfg := &Config{AppEnv: "development", JWTSecret: "change_this_secret", AppPublicURL: "http://localhost:5173", APIPublicURL: "http://localhost:8080", XenditMock: true}
	warnings, err := cfg.Validate()
	if err != nil || len(warnings) == 0 {
		t.Fatalf("expected warnings only, got %v %v", warnings, err)
	}
}

func TestValidateTrustedProxies(t *testing.T) {
	cfg := validProductionConfig()
	cfg.TrustedProxies = "10.0.0.0/8, 192.0.2.10"
	if _, err := cfg.Validate(); err != nil {
		t.Fatalf("valid TRUSTED_PROXIES refused: %v", err)
	}
	cfg.TrustedProxies = "10.0.0.0/8, proxy.internal"
	if _, err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatalf("invalid TRUSTED_PROXIES accepted in production: %v", err)
	}
	cfg.AppEnv = "development"
	if warnings, err := cfg.Validate(); err != nil || !strings.Contains(strings.Join(warnings, ";"), "TRUSTED_PROXIES") {
		t.Fatalf("invalid TRUSTED_PROXIES outside production: %v %v", warnings, err)
	}
}

func TestValidateRejectsPaymentMocksInProduction(t *testing.T) {
	for _, mock := range []string{"XENDIT_MOCK", "MIDTRANS_MOCK"} {
		cfg := validProductionConfig()
		cfg.XenditMock = mock == "XENDIT_MOCK"
		cfg.MidtransMock = mock == "MIDTRANS_MOCK"
		if _, err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), mock) {
			t.Fatalf("%s=true accepted in production: %v", mock, err)
		}
		cfg.AppEnv = "development"
		if warnings, err := cfg.Validate(); err != nil || !strings.Contains(strings.Join(warnings, ";"), mock) {
			t.Fatalf("%s=true outside production: %v %v", mock, warnings, err)
		}
	}
}

func TestValidateMidtransTrialAuthAmount(t *testing.T) {
	for _, amount := range []int{invalidSetting, 0, 999, 1000001} {
		cfg := validProductionConfig()
		cfg.MidtransTrialAuthAmount = amount
		if _, err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "MIDTRANS_TRIAL_AUTH_AMOUNT") {
			t.Fatalf("amount %d accepted: %v", amount, err)
		}
		if cfg.MidtransTrialAuthAmountOrDefault() != DefaultMidtransTrialAuthAmount {
			t.Fatalf("amount %d did not fall back to the default", amount)
		}
	}
	cfg := validProductionConfig()
	cfg.MidtransTrialAuthAmount = 5000
	if _, err := cfg.Validate(); err != nil || cfg.MidtransTrialAuthAmountOrDefault() != 5000 {
		t.Fatalf("valid amount refused: %v", err)
	}
	t.Setenv("MIDTRANS_TRIAL_AUTH_AMOUNT", "10rb")
	if Load().MidtransTrialAuthAmount != invalidSetting {
		t.Fatal("unreadable amount not reported")
	}
}

func TestValidateSecretVaultAndSuperAdminTOTP(t *testing.T) {
	cfg := validProductionConfig()
	cfg.PaymentCredentialEncryptionKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	cfg.PaymentCredentialKeyVersion = 1
	if _, err := cfg.Validate(); err != nil || cfg.SecretVaultOrNil() == nil || !cfg.SuperAdminTOTPRequired() {
		t.Fatalf("valid config refused: %v", err)
	}
	for name, change := range map[string]func(*Config){
		"short key":     func(c *Config) { c.PaymentCredentialEncryptionKey = "c2hvcnQ=" },
		"version 0":     func(c *Config) { c.PaymentCredentialKeyVersion = 0 },
		"bad previous":  func(c *Config) { c.PaymentCredentialPreviousKeys = "nonsense" },
		"optional totp": func(c *Config) { c.SuperAdminTOTP = "optional" },
		"unknown totp":  func(c *Config) { c.SuperAdminTOTP = "maybe" },
	} {
		bad := *cfg
		change(&bad)
		if _, err := bad.Validate(); err == nil {
			t.Errorf("%s accepted in production", name)
		}
	}
	optional := *cfg
	optional.SuperAdminTOTP = "optional"
	if optional.SuperAdminTOTPRequired() {
		t.Fatal("optional not honoured")
	}
}

func TestValidateWarnsThatEmailPreviewsHoldTokens(t *testing.T) {
	for _, env := range []string{"development", "production"} {
		cfg := validProductionConfig()
		cfg.AppEnv = env
		cfg.EmailDeliveryMode = "preview"
		cfg.EmailPreviewDir = "../.tmp/email-preview"
		warnings, err := cfg.Validate()
		if err != nil {
			t.Fatalf("%s: preview mode refused: %v", env, err)
		}
		found := false
		for _, w := range warnings {
			if strings.Contains(w, "EMAIL_DELIVERY_MODE=preview") && strings.Contains(w, "../.tmp/email-preview") &&
				strings.Contains(w, "tokens") && strings.Contains(w, "development use only") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: no preview token warning in %v", env, warnings)
		}
	}
	for _, mode := range []string{"smtp", "disabled", ""} {
		cfg := validProductionConfig()
		cfg.EmailDeliveryMode = mode
		if w := cfg.EmailPreviewWarning(); w != "" {
			t.Fatalf("mode %q: unexpected preview warning %q", mode, w)
		}
	}
	cfg := &Config{EmailDeliveryMode: " Preview "}
	if cfg.EmailPreviewWarning() == "" {
		t.Fatal("preview mode is matched case-insensitively, like Validate")
	}
}
