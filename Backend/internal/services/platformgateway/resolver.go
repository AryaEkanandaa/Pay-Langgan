// Package platformgateway holds PayLanggan's own Xendit keys, used for the
// subscription fees businesses pay PayLanggan. The Super Admin sets them in
// the console (platform_payment_gateway, sealed by the secret vault);
// without a saved key the XENDIT_* values from .env are used.
package platformgateway

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/secretvault"
	provider "pay-langgan/pkg/payment"
)

// subject binds sealed platform keys to PayLanggan; business keys are bound
// to business IDs, so neither opens as the other.
const subject = "platform"

// PreviousTokenGrace is how long webhooks signed with the replaced callback
// token are still accepted: payments started before the change may report
// back later.
const PreviousTokenGrace = 7 * 24 * time.Hour

// refreshEvery is how often the API and worker look for a newly saved key.
const refreshEvery = 30 * time.Second

// ErrNotConfigured: neither the console nor .env has a Xendit key.
var ErrNotConfigured = errors.New("kunci Xendit PayLanggan belum diatur")

// Credentials is what is sealed in platform_payment_gateway.
type Credentials struct {
	SecretKey     string `json:"xendit_secret_key"`
	CallbackToken string `json:"xendit_callback_token"`
}

func seal(vault *secretvault.Vault, c Credentials) ([]byte, error) {
	plain, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return vault.Seal(secretvault.PaymentGateway, subject, plain)
}

func open(vault *secretvault.Vault, sealed []byte) (Credentials, error) {
	var c Credentials
	if vault == nil {
		return c, secretvault.ErrUnavailable
	}
	plain, _, err := vault.Open(secretvault.PaymentGateway, subject, sealed)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(plain, &c)
	return c, err
}

// Resolver is the Xendit client for PayLanggan's own billing. Each call uses
// the key saved in the console, reloaded when it changes, or the .env client
// when none is saved. With XENDIT_MOCK on it always uses the .env (simulated)
// client, so local checkouts keep working.
type Resolver struct {
	db       sqlx.QueryerContext
	vault    *secretvault.Vault
	fallback *provider.XenditProvider
	mock     bool
	baseURL  string
	now      func() time.Time

	mu            sync.Mutex
	checked       time.Time
	loaded        bool
	version       int
	current       *provider.XenditProvider
	previousToken string
	previousUntil time.Time
}

// NewResolver reads saved keys through db (the worker or platform pool).
// fallback is the .env client and may be nil when .env has no key.
func NewResolver(db sqlx.QueryerContext, vault *secretvault.Vault, fallback *provider.XenditProvider, baseURL string, mock bool) *Resolver {
	return &Resolver{db: db, vault: vault, fallback: fallback, mock: mock, baseURL: baseURL, now: time.Now}
}

// Invalidate makes the next call read the saved key again.
func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.checked = time.Time{}
	r.mu.Unlock()
}

// Mock reports whether payments are simulated (XENDIT_MOCK).
func (r *Resolver) Mock() bool { return r.mock }

type row struct {
	Version       int        `db:"version"`
	Credentials   []byte     `db:"encrypted_credentials"`
	Previous      []byte     `db:"previous_credentials"`
	PreviousUntil *time.Time `db:"previous_valid_until"`
}

// refresh loads the saved key when it changed. Called with r.mu held.
func (r *Resolver) refresh(ctx context.Context) error {
	now := r.now()
	if r.loaded && now.Sub(r.checked) < refreshEvery {
		return nil
	}
	var saved row
	err := sqlx.GetContext(ctx, r.db, &saved, `SELECT version,encrypted_credentials,previous_credentials,previous_valid_until FROM platform_payment_gateway`)
	if errors.Is(err, sql.ErrNoRows) {
		r.loaded, r.checked, r.version, r.current, r.previousToken = true, now, 0, nil, ""
		return nil
	}
	if err != nil {
		if r.loaded {
			// Keep the last known key rather than switching to .env.
			slog.Warn("platform_gateway_refresh_failed", "error", err)
			return nil
		}
		return fmt.Errorf("load platform gateway: %w", err)
	}
	if r.loaded && saved.Version == r.version && r.current != nil {
		r.checked = now
		return nil
	}
	creds, err := open(r.vault, saved.Credentials)
	if err != nil {
		return fmt.Errorf("open platform gateway: %w", err)
	}
	client, err := provider.NewXenditProvider(creds.SecretKey, creds.CallbackToken, r.baseURL, false)
	if err != nil {
		return fmt.Errorf("platform gateway: %w", err)
	}
	r.previousToken, r.previousUntil = "", time.Time{}
	if saved.Previous != nil && saved.PreviousUntil != nil {
		if previous, err := open(r.vault, saved.Previous); err == nil {
			r.previousToken, r.previousUntil = previous.CallbackToken, *saved.PreviousUntil
		}
	}
	r.loaded, r.checked, r.version, r.current = true, now, saved.Version, client
	return nil
}

func (r *Resolver) client(ctx context.Context) (*provider.XenditProvider, error) {
	if r.mock {
		if r.fallback == nil {
			return nil, ErrNotConfigured
		}
		return r.fallback, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refresh(ctx); err != nil {
		return nil, err
	}
	if r.current != nil {
		return r.current, nil
	}
	if r.fallback != nil {
		return r.fallback, nil
	}
	return nil, ErrNotConfigured
}

// VerifyCallbackToken accepts the current key's token, and the replaced one
// for PreviousTokenGrace after a change.
func (r *Resolver) VerifyCallbackToken(token string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := r.client(ctx)
	if err == nil && client.VerifyCallbackToken(token) {
		return true
	}
	if r.mock {
		return false
	}
	r.mu.Lock()
	previous, until := r.previousToken, r.previousUntil
	r.mu.Unlock()
	return previous != "" && r.now().Before(until) && len(previous) == len(token) &&
		subtle.ConstantTimeCompare([]byte(previous), []byte(token)) == 1
}

func (r *Resolver) CreateCardSession(ctx context.Context, req provider.XenditSessionRequest) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateCardSession(ctx, req)
}

func (r *Resolver) GetCardSession(ctx context.Context, sessionID, referenceID string) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetCardSession(ctx, sessionID, referenceID)
}

func (r *Resolver) CancelCardSession(ctx context.Context, sessionID, referenceID string) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CancelCardSession(ctx, sessionID, referenceID)
}

func (r *Resolver) CreatePlatformComponentsSession(ctx context.Context, req provider.PlatformComponentsRequest) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreatePlatformComponentsSession(ctx, req)
}

func (r *Resolver) CreateHostedSession(ctx context.Context, req provider.HostedSessionRequest) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateHostedSession(ctx, req)
}

func (r *Resolver) GetHostedSession(ctx context.Context, sessionID string) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetHostedSession(ctx, sessionID)
}

func (r *Resolver) CancelHostedSession(ctx context.Context, sessionID, referenceID string) (*provider.XenditSessionResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CancelHostedSession(ctx, sessionID, referenceID)
}

func (r *Resolver) CreateRecurringCharge(ctx context.Context, req provider.RecurringChargeRequest) (*provider.RecurringChargeResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateRecurringCharge(ctx, req)
}

func (r *Resolver) GetRecurringCharge(ctx context.Context, id string) (*provider.RecurringChargeResponse, error) {
	c, err := r.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetRecurringCharge(ctx, id)
}

// EnvClient is the .env Xendit client: nil (and no error) when .env has no
// key, which is allowed once the key is saved in the console. XENDIT_MOCK
// always gets the simulated client.
func EnvClient(secretKey, callbackToken, baseURL string, mock bool) (*provider.XenditProvider, error) {
	if !mock && (strings.TrimSpace(secretKey) == "" || strings.TrimSpace(callbackToken) == "") {
		return nil, nil
	}
	return provider.NewXenditProvider(secretKey, callbackToken, baseURL, mock)
}
