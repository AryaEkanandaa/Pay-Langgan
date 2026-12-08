package platformgateway

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/secretvault"
	"pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/utils"
)

// Key prefixes Xendit gives test and live secret keys.
const (
	sandboxPrefix    = "xnd_development_"
	productionPrefix = "xnd_production_"
)

// ConsolePath is the console page; emails link to it.
const ConsolePath = "/dashboard/platform/payment-gateway"

// TOTPConfirmer checks a fresh authenticator code of the acting Super Admin.
type TOTPConfirmer func(ctx context.Context, userID, code string) error

// Input is a new key from the console.
type Input struct {
	Environment   string `json:"environment"`
	SecretKey     string `json:"xendit_secret_key"`
	CallbackToken string `json:"xendit_callback_token"`
	TOTPCode      string `json:"totp_code"`
}

// Summary is what the console shows; it never contains a key.
type Summary struct {
	// Source is "database" (saved in the console), "env" (.env) or "none".
	Source        string     `json:"source"`
	Provider      string     `json:"provider"`
	Environment   string     `json:"environment,omitempty"`
	KeyHint       string     `json:"key_hint,omitempty"`
	Status        string     `json:"status,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
	UpdatedByName string     `json:"updated_by_name,omitempty"`
	PreviousUntil *time.Time `json:"previous_valid_until,omitempty"`
	WebhookURL    string     `json:"webhook_url"`
	// Mock: XENDIT_MOCK is on, so payments are simulated whatever is saved.
	Mock bool `json:"mock"`
}

// Service saves and removes PayLanggan's Xendit key from the console. It
// runs on the platform pool.
type Service struct {
	db         *database.DB
	vault      *secretvault.Vault
	confirm    TOTPConfirmer
	verify     payment.CredentialVerifier
	webhookURL string
	envKey     bool
	mock       bool
	// changed tells the API's resolver to reload at once.
	changed func()
	now     func() time.Time
}

// NewService builds the console service. envKey reports whether .env has a
// Xendit key (the fallback); apiPublicURL is where Xendit sends webhooks.
func NewService(db *database.DB, vault *secretvault.Vault, confirm TOTPConfirmer, apiPublicURL string, envKey, mock bool, changed func()) *Service {
	return &Service{db: db, vault: vault, confirm: confirm, verify: payment.ProviderCredentialVerifier("https://api.xendit.co", "", ""),
		webhookURL: strings.TrimRight(strings.TrimSpace(apiPublicURL), "/") + "/api/v1/webhooks/xendit/platform-payment-sessions",
		envKey:     envKey, mock: mock, changed: changed, now: time.Now}
}

// SetCredentialVerifier replaces the live Xendit check (tests).
func (s *Service) SetCredentialVerifier(verify payment.CredentialVerifier) { s.verify = verify }

// Summary describes the key in use without revealing it.
func (s *Service) Summary(ctx context.Context) (*Summary, error) {
	out := &Summary{Provider: "xendit", WebhookURL: s.webhookURL, Mock: s.mock}
	var saved struct {
		Environment   string     `db:"environment"`
		KeyHint       string     `db:"key_hint"`
		VerifiedAt    *time.Time `db:"verified_at"`
		UpdatedAt     time.Time  `db:"updated_at"`
		UpdatedByName *string    `db:"updated_by_name"`
		PreviousUntil *time.Time `db:"previous_valid_until"`
	}
	err := s.db.GetContext(ctx, &saved, `SELECT g.environment,g.key_hint,g.verified_at,g.updated_at,g.previous_valid_until,u.name AS updated_by_name
 FROM platform_payment_gateway g LEFT JOIN users u ON u.id=g.updated_by`)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		out.Source = "none"
		if s.envKey {
			out.Source = "env"
		}
		return out, nil
	case err != nil:
		return nil, err
	}
	out.Source, out.Environment, out.KeyHint, out.UpdatedAt = "database", saved.Environment, saved.KeyHint, &saved.UpdatedAt
	out.Status = "unchecked"
	if saved.VerifiedAt != nil {
		out.Status = "verified"
	}
	if saved.UpdatedByName != nil {
		out.UpdatedByName = *saved.UpdatedByName
	}
	if saved.PreviousUntil != nil && s.now().Before(*saved.PreviousUntil) {
		out.PreviousUntil = saved.PreviousUntil
	}
	return out, nil
}

func clean(in Input) (Input, error) {
	in.Environment = strings.ToLower(strings.TrimSpace(in.Environment))
	in.SecretKey = strings.TrimSpace(in.SecretKey)
	in.CallbackToken = strings.TrimSpace(in.CallbackToken)
	if in.Environment != "sandbox" && in.Environment != "production" {
		return in, fmt.Errorf("%w: pilih mode sandbox atau production", utils.ErrBadRequest)
	}
	if in.SecretKey == "" || in.CallbackToken == "" || len(in.SecretKey) > 512 || len(in.CallbackToken) > 512 {
		return in, fmt.Errorf("%w: Secret API Key dan Webhook Verification Token wajib diisi", utils.ErrBadRequest)
	}
	prefix, label := sandboxPrefix, "sandbox"
	if in.Environment == "production" {
		prefix, label = productionPrefix, "production"
	}
	if !strings.HasPrefix(in.SecretKey, prefix) {
		return in, fmt.Errorf("%w: secret key mode %s Xendit diawali %s", utils.ErrBadRequest, label, prefix)
	}
	return in, nil
}

func keyHint(secret string) string {
	if len(secret) <= 4 {
		return secret
	}
	return secret[len(secret)-4:]
}

// Save stores a new key after a fresh TOTP code and a read-only check with
// Xendit. The replaced key's callback token keeps working for
// PreviousTokenGrace, and every Super Admin is emailed.
func (s *Service) Save(ctx context.Context, in Input, actorID string) (*Summary, error) {
	if s.vault == nil {
		return nil, fmt.Errorf("%w: enkripsi kredensial (PAYMENT_CREDENTIAL_ENCRYPTION_KEY) belum diatur", utils.ErrConflict)
	}
	in, err := clean(in)
	if err != nil {
		return nil, err
	}
	if err = s.confirm(ctx, actorID, in.TOTPCode); err != nil {
		return nil, err
	}
	check := payment.CredentialsUnchecked
	if s.verify != nil {
		verifyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		check = s.verify(verifyCtx, payment.BusinessGatewayInput{Provider: "xendit", Environment: in.Environment,
			XenditSecretKey: in.SecretKey, XenditCallbackToken: in.CallbackToken})
		cancel()
	}
	if check == payment.CredentialsRejected {
		return nil, &payment.ErrCredentialsRejected{Provider: "xendit"}
	}
	sealed, err := seal(s.vault, Credentials{SecretKey: in.SecretKey, CallbackToken: in.CallbackToken})
	if err != nil {
		return nil, err
	}
	var verifiedAt *time.Time
	if check == payment.CredentialsVerified {
		now := s.now()
		verifiedAt = &now
	}
	hint := keyHint(in.SecretKey)
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		var old struct {
			Environment string `db:"environment"`
			KeyHint     string `db:"key_hint"`
			Credentials []byte `db:"encrypted_credentials"`
			Version     int    `db:"version"`
		}
		err := tx.GetContext(ctx, &old, `SELECT environment,key_hint,encrypted_credentials,version FROM platform_payment_gateway FOR UPDATE`)
		var oldValue models.JSONMap
		version := 1
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, `INSERT INTO platform_payment_gateway(environment,encrypted_credentials,key_hint,verified_at,updated_by)
 VALUES($1,$2,$3,$4,$5)`, in.Environment, sealed, hint, verifiedAt, actorID)
		case err != nil:
			return err
		default:
			version = old.Version + 1
			oldValue = models.JSONMap{"environment": old.Environment, "key_hint": old.KeyHint}
			_, err = tx.ExecContext(ctx, `UPDATE platform_payment_gateway SET environment=$1,encrypted_credentials=$2,key_hint=$3,verified_at=$4,
 updated_by=$5,previous_credentials=$6,previous_valid_until=$7,version=$8,updated_at=NOW()`,
				in.Environment, sealed, hint, verifiedAt, actorID, old.Credentials, s.now().Add(PreviousTokenGrace), version)
		}
		if err != nil {
			return err
		}
		if err = audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "update_platform_gateway",
			EntityType: "platform_payment_gateway", EntityID: "xendit", OldValue: oldValue,
			NewValue: models.JSONMap{"environment": in.Environment, "key_hint": hint, "verified": verifiedAt != nil}}); err != nil {
			return err
		}
		return s.notify(ctx, tx, actorID, fmt.Sprintf("v%d", version), changedNotice(in.Environment, hint, s.now()))
	})
	if err != nil {
		return nil, err
	}
	if s.changed != nil {
		s.changed()
	}
	return s.Summary(ctx)
}

// Remove deletes the saved key; the API and worker go back to .env.
func (s *Service) Remove(ctx context.Context, totpCode, actorID string) (*Summary, error) {
	if err := s.confirm(ctx, actorID, totpCode); err != nil {
		return nil, err
	}
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		var old struct {
			Environment string `db:"environment"`
			KeyHint     string `db:"key_hint"`
			Version     int    `db:"version"`
		}
		err := tx.GetContext(ctx, &old, `DELETE FROM platform_payment_gateway RETURNING environment,key_hint,version`)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: belum ada kunci yang disimpan di konsol", utils.ErrConflict)
		}
		if err != nil {
			return err
		}
		if err = audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "remove_platform_gateway",
			EntityType: "platform_payment_gateway", EntityID: "xendit",
			OldValue: models.JSONMap{"environment": old.Environment, "key_hint": old.KeyHint}}); err != nil {
			return err
		}
		return s.notify(ctx, tx, actorID, fmt.Sprintf("removed-v%d", old.Version), removedNotice(s.envKey, s.now()))
	})
	if err != nil {
		return nil, err
	}
	if s.changed != nil {
		s.changed()
	}
	return s.Summary(ctx)
}

func (s *Service) withTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// notify queues an email to every active Super Admin, naming who acted.
func (s *Service) notify(ctx context.Context, tx *sqlx.Tx, actorID, change string, notice platformbilling.Notice) error {
	var actor string
	if err := tx.GetContext(ctx, &actor, `SELECT name FROM users WHERE id=$1`, actorID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if actor == "" {
		actor = "Seorang Super Admin"
	}
	notice.Paragraphs = append([]string{"Diubah oleh " + actor + "."}, notice.Paragraphs...)
	_, err := tx.ExecContext(ctx, `INSERT INTO platform_email_deliveries(kind,dedupe_key,recipient,props)
 SELECT 'gateway_changed',$1||':'||u.id,lower(u.email),$2 FROM users u
 WHERE u.role='super_admin' AND u.deactivated_at IS NULL ON CONFLICT DO NOTHING`, "gateway_changed:"+change, notice.JSON())
	return err
}

func when(at time.Time) string {
	return platformbilling.FormatDate(at) + " pukul " + at.In(jakarta).Format("15.04") + " WIB"
}

var jakarta = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}()

func changedNotice(environment, hint string, at time.Time) platformbilling.Notice {
	mode := "sandbox"
	if environment == "production" {
		mode = "production"
	}
	return platformbilling.Notice{
		Subject: "Kunci Xendit PayLanggan diganti",
		Heading: "Kunci Xendit PayLanggan diganti",
		Paragraphs: []string{
			fmt.Sprintf("Pembayaran langganan PayLanggan sekarang memakai kunci Xendit mode %s yang berakhiran %s, sejak %s.", mode, hint, when(at)),
			"Webhook dari kunci sebelumnya masih diterima selama 7 hari. Jika Anda tidak mengenali perubahan ini, segera periksa Aktivitas platform dan ganti kuncinya.",
		},
		ActionLabel: "Buka pengaturan gateway",
		ActionPath:  ConsolePath,
	}
}

func removedNotice(envKey bool, at time.Time) platformbilling.Notice {
	next := "Belum ada kunci Xendit di .env server, jadi pembayaran langganan PayLanggan tidak bisa diproses sampai kunci disimpan lagi."
	if envKey {
		next = "Pembayaran langganan PayLanggan kembali memakai kunci Xendit dari .env server."
	}
	return platformbilling.Notice{
		Subject:     "Kunci Xendit PayLanggan dihapus dari konsol",
		Heading:     "Kunci Xendit PayLanggan dihapus",
		Paragraphs:  []string{fmt.Sprintf("Kunci Xendit yang disimpan di konsol dihapus pada %s.", when(at)), next},
		ActionLabel: "Buka pengaturan gateway",
		ActionPath:  ConsolePath,
	}
}
