package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// IsProduction reports whether APP_ENV is production. Only production turns
// configuration warnings into startup errors.
func (c *Config) IsProduction() bool {
	return strings.EqualFold(strings.TrimSpace(c.AppEnv), "production")
}

// Validate checks settings that are easy to forget when deploying. It returns
// problems that must stop the API in production and warnings that should be
// logged. Outside production every problem is reported as a warning so local
// development keeps working with the defaults.
func (c *Config) Validate() (warnings []string, err error) {
	var problems []string
	secret := strings.TrimSpace(c.JWTSecret)
	if secret == "" || secret == "change_this_secret" || secret == "change_this_secret_to_a_random_string" || len(secret) < 32 {
		problems = append(problems, "JWT_SECRET must be a random value of at least 32 characters")
	}
	if strings.TrimSpace(c.PaymentCredentialEncryptionKey) == "" {
		problems = append(problems, "PAYMENT_CREDENTIAL_ENCRYPTION_KEY is empty, so gateway credentials cannot be saved")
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
	if c.XenditMock {
		warnings = append(warnings, "XENDIT_MOCK=true: Xendit payments are simulated")
	}
	if c.MidtransMock {
		warnings = append(warnings, "MIDTRANS_MOCK=true: Midtrans payments are simulated")
	}
	if mode := strings.ToLower(strings.TrimSpace(c.EmailDeliveryMode)); mode != "smtp" {
		warnings = append(warnings, fmt.Sprintf("EMAIL_DELIVERY_MODE=%s: emails are not sent to customers", mode))
	}
	localDB := c.DBHost == "localhost" || c.DBHost == "127.0.0.1" || strings.HasPrefix(c.DBHost, "/")
	if strings.EqualFold(c.DBSSLMode, "disable") && !localDB {
		warnings = append(warnings, "DB_SSLMODE=disable while the database is on another host")
	}

	if !c.IsProduction() {
		return append(problems, warnings...), nil
	}
	if len(problems) > 0 {
		return warnings, errors.New("invalid production configuration: " + strings.Join(problems, "; "))
	}
	return warnings, nil
}
