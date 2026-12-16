package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	PublicAssetURL    string
	InvoiceAssetDir   string
	AssetStorage      string
	AssetLocalDir     string
	S3Endpoint        string
	S3Region          string
	S3Bucket          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3Insecure        bool
	MailFromName      string
	// SESTopicARN is the SNS topic that delivers SES bounce and complaint
	// notifications; webhooks from any other topic are rejected.
	SESTopicARN string
	// BrevoWebhookToken is the bearer token Brevo sends with its webhooks.
	BrevoWebhookToken string
	EmailDeliveryMode string
	EmailPreviewDir   string
	EmailRendererURL  string
	MailFrom          string
	SMTPHost          string
	SMTPPort          string
	SMTPUsername      string
	SMTPPassword      string
	SMTPImplicitTLS   bool
	AppName           string
	AppEnv            string
	AppPort           string
	AppPublicURL      string
	APIPublicURL      string
	// TrustedProxies lists the reverse proxies (CIDR or single addresses)
	// whose X-Forwarded-For is believed. Empty: the TCP peer is the client.
	TrustedProxies string

	DBHost                string
	DBPort                string
	DBUser                string
	DBPassword            string
	DBName                string
	DBSSLMode             string
	RLSTenantDBUser       string
	RLSTenantDBPassword   string
	RLSIdentityDBUser     string
	RLSIdentityDBPassword string
	RLSResolverDBUser     string
	RLSResolverDBPassword string
	RLSWorkerDBUser       string
	RLSWorkerDBPassword   string
	RLSPlatformDBUser     string
	RLSPlatformDBPassword string

	JWTSecret    string
	JWTExpiresIn time.Duration

	MidtransServerKey string
	MidtransClientKey string
	MidtransBaseURL   string
	MidtransMock      bool
	// MidtransTrialAuthAmount is held on a card (and cancelled at once) to
	// verify it for a Midtrans trial. See MidtransTrialAuthAmountOrDefault.
	MidtransTrialAuthAmount int

	PaymentCredentialEncryptionKey string
	// PaymentCredentialKeyVersion numbers the current key (1-255); it is
	// stored with every sealed value. PaymentCredentialPreviousKeys lists
	// earlier keys ("version:base64key,...") kept to open values they sealed
	// until Backend/.tmp/vault-rekey-migration has sealed them again.
	PaymentCredentialKeyVersion   int
	PaymentCredentialPreviousKeys string
	// SuperAdminTOTP is "required" (default): a Super Admin without an
	// enrolled authenticator cannot sign in. "optional" lets them sign in
	// with a password only (not allowed in production).
	SuperAdminTOTP string

	XenditSecretKey     string
	XenditCallbackToken string
	XenditBaseURL       string
	XenditMock          bool
	XenditReturnBaseURL string
	CheckoutTTL         time.Duration
	AutopayEnabled      bool

	TenantPools TenantPools
	// Worker configures cmd/worker (see worker.go and ValidateWorker).
	Worker Worker
}

func Load() *Config {
	if envFile := os.Getenv("PAYLANGGAN_ENV_FILE"); envFile != "" {
		if err := godotenv.Load(envFile); err != nil {
			panic(fmt.Errorf("load PayLanggan environment file: %w", err))
		}
	} else {
		_ = godotenv.Load()
	}

	return &Config{
		PublicAssetURL:    getEnv("PUBLIC_ASSET_URL", ""),
		InvoiceAssetDir:   getEnv("INVOICE_ASSET_DIR", "./storage/invoice-logos"),
		AssetStorage:      getEnv("ASSET_STORAGE", "local"),
		AssetLocalDir:     getEnv("ASSET_LOCAL_DIR", "./storage/assets"),
		S3Endpoint:        getEnv("S3_ENDPOINT", ""),
		S3Region:          getEnv("S3_REGION", ""),
		S3Bucket:          getEnv("S3_BUCKET", ""),
		S3AccessKeyID:     getEnv("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey: getEnv("S3_SECRET_ACCESS_KEY", ""),
		S3Insecure:        getBool("S3_INSECURE", false),
		MailFromName:      getEnv("MAIL_FROM_NAME", "PayLanggan"),
		SESTopicARN:       getEnv("SES_SNS_TOPIC_ARN", ""),
		BrevoWebhookToken: getEnv("BREVO_WEBHOOK_TOKEN", ""),
		EmailDeliveryMode: getEnv("EMAIL_DELIVERY_MODE", "disabled"),
		EmailPreviewDir:   getEnv("EMAIL_PREVIEW_DIR", "../.tmp/email-preview"),
		EmailRendererURL:  getEnv("EMAIL_RENDERER_URL", ""),
		MailFrom:          getEnv("MAIL_FROM", ""),
		SMTPHost:          getEnv("SMTP_HOST", ""),
		SMTPPort:          getEnv("SMTP_PORT", "587"),
		SMTPUsername:      getEnv("SMTP_USERNAME", ""),
		SMTPPassword:      getEnv("SMTP_PASSWORD", ""),
		SMTPImplicitTLS:   getBool("SMTP_IMPLICIT_TLS", false),
		AppName:           getEnv("APP_NAME", "PAY-LANGGAN.COM"),
		AppEnv:            getEnv("APP_ENV", "development"),
		AppPort:           getEnv("APP_PORT", "8080"),
		AppPublicURL:      getEnv("APP_PUBLIC_URL", "http://localhost:5173"),
		APIPublicURL:      getEnv("API_PUBLIC_URL", "http://localhost:8080"),
		TrustedProxies:    getEnv("TRUSTED_PROXIES", ""),

		DBHost:                getEnv("DB_HOST", "localhost"),
		DBPort:                getEnv("DB_PORT", "5432"),
		DBUser:                getEnv("DB_USER", "postgres"),
		DBPassword:            getEnv("DB_PASSWORD", "postgres"),
		DBName:                getEnv("DB_NAME", "pay_langgan"),
		DBSSLMode:             getEnv("DB_SSLMODE", "disable"),
		RLSTenantDBUser:       getEnv("RLS_TENANT_DB_USER", ""),
		RLSTenantDBPassword:   getEnv("RLS_TENANT_DB_PASSWORD", ""),
		RLSIdentityDBUser:     getEnv("RLS_IDENTITY_DB_USER", ""),
		RLSIdentityDBPassword: getEnv("RLS_IDENTITY_DB_PASSWORD", ""),
		RLSResolverDBUser:     getEnv("RLS_RESOLVER_DB_USER", ""),
		RLSResolverDBPassword: getEnv("RLS_RESOLVER_DB_PASSWORD", ""),
		RLSWorkerDBUser:       getEnv("RLS_WORKER_DB_USER", ""),
		RLSWorkerDBPassword:   getEnv("RLS_WORKER_DB_PASSWORD", ""),
		RLSPlatformDBUser:     getEnv("RLS_PLATFORM_DB_USER", ""),
		RLSPlatformDBPassword: getEnv("RLS_PLATFORM_DB_PASSWORD", ""),

		JWTSecret:    getEnv("JWT_SECRET", "change_this_secret"),
		JWTExpiresIn: getDuration("JWT_EXPIRES_IN", 24*time.Hour),

		MidtransServerKey:              getEnv("MIDTRANS_SERVER_KEY", ""),
		MidtransClientKey:              getEnv("MIDTRANS_CLIENT_KEY", ""),
		MidtransBaseURL:                getEnv("MIDTRANS_BASE_URL", "https://api.sandbox.midtrans.com"),
		MidtransMock:                   getBool("MIDTRANS_MOCK", true),
		MidtransTrialAuthAmount:        strictInt("MIDTRANS_TRIAL_AUTH_AMOUNT", DefaultMidtransTrialAuthAmount),
		PaymentCredentialEncryptionKey: getEnv("PAYMENT_CREDENTIAL_ENCRYPTION_KEY", ""),
		PaymentCredentialKeyVersion:    strictInt("PAYMENT_CREDENTIAL_KEY_VERSION", 1),
		PaymentCredentialPreviousKeys:  getEnv("PAYMENT_CREDENTIAL_PREVIOUS_KEYS", ""),
		SuperAdminTOTP:                 getEnv("SUPER_ADMIN_TOTP", "required"),

		XenditSecretKey:     getEnv("XENDIT_SECRET_KEY", ""),
		XenditCallbackToken: getEnv("XENDIT_CALLBACK_TOKEN", ""),
		XenditBaseURL:       getEnv("XENDIT_BASE_URL", "https://api.xendit.co"),
		XenditMock:          getBool("XENDIT_MOCK", true),
		XenditReturnBaseURL: getEnv("XENDIT_RETURN_BASE_URL", "https://paylanggan.example"),
		CheckoutTTL:         getDuration("CHECKOUT_TTL", 24*time.Hour),
		AutopayEnabled:      getBool("AUTOPAY_ENABLED", false),
		TenantPools:         loadTenantPools(),
		Worker:              loadWorker(),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getBool(key string, fallback bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return fallback
	}
	return b
}

func getInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return i
}

func getDuration(key string, fallback time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return fallback
	}
	return d
}
