package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"pay-langgan/internal/utils"
)

// EmailPreviewWarning is the startup warning for EMAIL_DELIVERY_MODE=preview,
// or "" in any other mode. Preview files hold the full email, including live
// checkout, invoice, portal and password reset links with their public
// tokens: anyone who can read EMAIL_PREVIEW_DIR can use them.
func (c *Config) EmailPreviewWarning() string {
	if !strings.EqualFold(strings.TrimSpace(c.EmailDeliveryMode), "preview") {
		return ""
	}
	return "EMAIL_DELIVERY_MODE=preview: preview files in " + c.EmailPreviewDir +
		" contain live public links and tokens (checkout, invoice, portal, password reset); development use only"
}

// IsProduction reports whether APP_ENV is production. Only production turns
// configuration warnings into startup errors.
func (c *Config) IsProduction() bool {
	return strings.EqualFold(strings.TrimSpace(c.AppEnv), "production")
}

// Validate checks settings that are easy to forget when deploying. It returns
// problems that must stop the API in production and warnings that should be
// logged. Outside production every problem is reported as a warning so local
// development keeps working with the defaults.
// ValidateWorker checks the settings cmd/worker reads, with the same rule as
// Validate: in production problems stop the worker, elsewhere they are
// returned as warnings and the defaults are used (Worker.Effective).
func (c *Config) ValidateWorker() (warnings []string, err error) {
	var problems []string
	if strings.TrimSpace(c.RLSWorkerDBUser) == "" || strings.TrimSpace(c.RLSWorkerDBPassword) == "" {
		problems = append(problems, "RLS_WORKER_DB_USER and RLS_WORKER_DB_PASSWORD are required")
	}
	problems = append(problems, c.Worker.problems()...)
	warnings = append(warnings, c.Worker.warnings()...)
	if !c.IsProduction() {
		return append(problems, warnings...), nil
	}
	if len(problems) > 0 {
		return warnings, errors.New("invalid production worker configuration: " + strings.Join(problems, "; "))
	}
	return warnings, nil
}

func (c *Config) Validate() (warnings []string, err error) {
	var problems []string
	secret := strings.TrimSpace(c.JWTSecret)
	if secret == "" || secret == "change_this_secret" || secret == "change_this_secret_to_a_random_string" || len(secret) < 32 {
		problems = append(problems, "JWT_SECRET must be a random value of at least 32 characters")
	}
	if strings.TrimSpace(c.PaymentCredentialEncryptionKey) == "" {
		problems = append(problems, "PAYMENT_CREDENTIAL_ENCRYPTION_KEY is empty, so gateway credentials cannot be saved")
	} else if _, vaultErr := c.SecretVault(); vaultErr != nil {
		problems = append(problems, "PAYMENT_CREDENTIAL_ENCRYPTION_KEY, PAYMENT_CREDENTIAL_KEY_VERSION or PAYMENT_CREDENTIAL_PREVIOUS_KEYS: "+vaultErr.Error())
	}
	rls := map[string]string{
		"RLS_TENANT_DB_USER": c.RLSTenantDBUser, "RLS_TENANT_DB_PASSWORD": c.RLSTenantDBPassword,
		"RLS_IDENTITY_DB_USER": c.RLSIdentityDBUser, "RLS_IDENTITY_DB_PASSWORD": c.RLSIdentityDBPassword,
		"RLS_RESOLVER_DB_USER": c.RLSResolverDBUser, "RLS_RESOLVER_DB_PASSWORD": c.RLSResolverDBPassword,
		"RLS_WORKER_DB_USER": c.RLSWorkerDBUser, "RLS_WORKER_DB_PASSWORD": c.RLSWorkerDBPassword,
		"RLS_PLATFORM_DB_USER": c.RLSPlatformDBUser, "RLS_PLATFORM_DB_PASSWORD": c.RLSPlatformDBPassword,
	}
	for _, key := range []string{"RLS_TENANT_DB_USER", "RLS_TENANT_DB_PASSWORD", "RLS_IDENTITY_DB_USER", "RLS_IDENTITY_DB_PASSWORD",
		"RLS_RESOLVER_DB_USER", "RLS_RESOLVER_DB_PASSWORD", "RLS_WORKER_DB_USER", "RLS_WORKER_DB_PASSWORD",
		"RLS_PLATFORM_DB_USER", "RLS_PLATFORM_DB_PASSWORD"} {
		if strings.TrimSpace(rls[key]) == "" {
			problems = append(problems, key+" is empty")
		}
	}
	for key, value := range map[string]string{"APP_PUBLIC_URL": c.AppPublicURL, "API_PUBLIC_URL": c.APIPublicURL} {
		parsed, parseErr := url.Parse(value)
		if parseErr != nil || parsed.Host == "" {
			problems = append(problems, key+" is not a valid URL")
			continue
		}
		host := parsed.Hostname()
		if parsed.Scheme != "https" || host == "localhost" || host == "127.0.0.1" {
			warnings = append(warnings, key+" should be the public HTTPS address of the deployed site")
		}
	}
	problems = append(problems, c.TenantPools.problems()...)
	switch c.SuperAdminTOTP {
	case "", "required":
	case "optional":
		problems = append(problems, "SUPER_ADMIN_TOTP=optional: Super Admins can sign in without an authenticator code; set SUPER_ADMIN_TOTP=required")
	default:
		problems = append(problems, "SUPER_ADMIN_TOTP must be required or optional")
	}
	if !midtransTrialAuthAmountValid(c.MidtransTrialAuthAmount) {
		problems = append(problems, fmt.Sprintf("MIDTRANS_TRIAL_AUTH_AMOUNT must be a whole number of rupiah between %d and %d", minMidtransTrialAuthAmount, maxMidtransTrialAuthAmount))
	}
	if _, proxyErr := utils.ParseTrustedProxies(c.TrustedProxies); proxyErr != nil {
		problems = append(problems, proxyErr.Error())
	}
	// Both default to true, so a production deployment must turn them off
	// explicitly: simulated payments would mark real invoices paid.
	if c.XenditMock {
		problems = append(problems, "XENDIT_MOCK=true: Xendit payments are simulated; set XENDIT_MOCK=false")
	}
	if c.MidtransMock {
		problems = append(problems, "MIDTRANS_MOCK=true: Midtrans payments are simulated; set MIDTRANS_MOCK=false")
	}
	if mode := strings.ToLower(strings.TrimSpace(c.EmailDeliveryMode)); mode != "smtp" {
		warnings = append(warnings, fmt.Sprintf("EMAIL_DELIVERY_MODE=%s: emails are not sent to customers", mode))
	}
	if warning := c.EmailPreviewWarning(); warning != "" {
		warnings = append(warnings, warning)
	}
	if mode := strings.ToLower(strings.TrimSpace(c.EmailDeliveryMode)); (mode == "smtp" || mode == "preview") && strings.TrimSpace(c.EmailRendererURL) == "" {
		problems = append(problems, "EMAIL_RENDERER_URL is required when EMAIL_DELIVERY_MODE is "+mode+" (start it with npm run email:serve in Frontend)")
	}
	if storage := strings.ToLower(strings.TrimSpace(c.AssetStorage)); storage != "s3" {
		warnings = append(warnings, "ASSET_STORAGE="+storage+": logos are stored on this server's disk (development only)")
	} else if c.S3Endpoint == "" || c.S3Bucket == "" || c.S3AccessKeyID == "" || c.S3SecretAccessKey == "" {
		problems = append(problems, "ASSET_STORAGE=s3 requires S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY")
	}
	if parsed, parseErr := url.Parse(c.PublicAssetURL); c.PublicAssetURL == "" || parseErr != nil || parsed.Scheme != "https" || parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" {
		warnings = append(warnings, "PUBLIC_ASSET_URL is not a public HTTPS address, so email clients cannot load business logos")
	}
	localDB := c.DBHost == "localhost" || c.DBHost == "127.0.0.1" || strings.HasPrefix(c.DBHost, "/")
	if strings.EqualFold(c.DBSSLMode, "disable") && !localDB {
		warnings = append(warnings, "DB_SSLMODE=disable while the database is on another host")
	}

	if c.IsProduction() && !strings.EqualFold(strings.TrimSpace(c.AssetStorage), "s3") {
		problems = append(problems, "ASSET_STORAGE must be s3 in production")
	}
	if !c.IsProduction() {
		return append(problems, warnings...), nil
	}
	if len(problems) > 0 {
		return warnings, errors.New("invalid production configuration: " + strings.Join(problems, "; "))
	}
	return warnings, nil
}
