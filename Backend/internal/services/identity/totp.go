package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/secretvault"
	"pay-langgan/internal/totp"
	"pay-langgan/internal/utils"
)

// Super Admins sign in with a password and a TOTP code. The secret is
// enrolled (or replaced, which is also the recovery path) on the server with
// go run ./cmd/create-super-admin -enroll-totp -email ...: whoever can run it
// already has the database credentials, so it adds no new way in.

// TOTPIssuer names PayLanggan in authenticator apps.
const TOTPIssuer = "PayLanggan"

var (
	// ErrTOTPRequired: the password is right, a code is needed (HTTP 428).
	ErrTOTPRequired = errors.New("Masukkan kode 6 digit dari aplikasi autentikator.")
	// ErrTOTPInvalid: the code is wrong, expired or was used already.
	ErrTOTPInvalid = errors.New("Kode autentikator salah atau sudah dipakai. Tunggu kode berikutnya lalu coba lagi.")
	// ErrTOTPNotEnrolled: TOTP is required and this Super Admin has none.
	ErrTOTPNotEnrolled = errors.New("Akun Super Admin ini belum memakai aplikasi autentikator. Aktifkan dari server dengan: go run ./cmd/create-super-admin -enroll-totp -email <email>")
)

// checkSuperAdminTOTP runs after the password was verified, so its answers
// reveal nothing to someone who does not know the password.
func (s *AuthService) checkSuperAdminTOTP(ctx context.Context, user *models.User, code string) error {
	if user.TOTPEnabledAt == nil || len(user.TOTPSecret) == 0 {
		if s.cfg.SuperAdminTOTPRequired() {
			return ErrTOTPNotEnrolled
		}
		slog.Warn("super_admin_login_without_totp", "user_id", user.ID)
		return nil
	}
	if strings.TrimSpace(code) == "" {
		return ErrTOTPRequired
	}
	if s.vault == nil {
		return fmt.Errorf("open TOTP secret: %w", secretvault.ErrUnavailable)
	}
	secret, _, err := s.vault.Open(secretvault.TOTP, user.ID, user.TOTPSecret)
	if err != nil {
		return fmt.Errorf("open TOTP secret: %w", err)
	}
	step, ok := totp.Verify(secret, code, time.Now())
	if !ok {
		return ErrTOTPInvalid
	}
	fresh, err := s.authRepo.UseTOTPStep(ctx, user.ID, step)
	if err != nil {
		return err
	}
	if !fresh {
		return ErrTOTPInvalid
	}
	return nil
}

// ConfirmSuperAdminTOTP asks an active Super Admin for a fresh code before a
// sensitive change, such as PayLanggan's payment gateway keys. A code is
// accepted once, so it cannot be reused for a sign-in or a second change.
func (s *AuthService) ConfirmSuperAdminTOTP(ctx context.Context, userID, code string) error {
	if !utils.IsID(userID) {
		return ErrTOTPInvalid
	}
	user, err := s.authRepo.FindUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || user.Role != string(models.RoleSuperAdmin) || user.DeactivatedAt != nil {
		return ErrTOTPInvalid
	}
	return s.checkSuperAdminTOTP(ctx, user, code)
}

// TOTPEnrollment is a new secret waiting for its first code.
type TOTPEnrollment struct {
	UserID string
	Email  string
	Secret []byte
}

// URI is the otpauth:// link for authenticator apps (shown as text or QR).
func (e *TOTPEnrollment) URI() string {
	return totp.URI(TOTPIssuer, e.Email, e.Secret)
}

// BeginSuperAdminTOTP creates a secret for an active Super Admin. Nothing is
// stored until FinishSuperAdminTOTP confirms a code from the app.
func (s *AuthService) BeginSuperAdminTOTP(email string) (*TOTPEnrollment, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.authRepo.FindUserByEmail(email)
	if err != nil {
		return nil, err
	}
	if user == nil || user.Role != string(models.RoleSuperAdmin) || user.DeactivatedAt != nil {
		return nil, fmt.Errorf("%w: tidak ada super admin aktif dengan email ini", utils.ErrNotFound)
	}
	if s.vault == nil {
		return nil, fmt.Errorf("TOTP needs PAYMENT_CREDENTIAL_ENCRYPTION_KEY: %w", secretvault.ErrUnavailable)
	}
	secret, err := totp.NewSecret()
	if err != nil {
		return nil, err
	}
	return &TOTPEnrollment{UserID: user.ID, Email: user.Email, Secret: secret}, nil
}

// FinishSuperAdminTOTP stores the secret once code proves the app has it. It
// replaces an earlier secret, which is how a lost device is recovered.
func (s *AuthService) FinishSuperAdminTOTP(ctx context.Context, enrollment *TOTPEnrollment, code string) error {
	step, ok := totp.Verify(enrollment.Secret, code, time.Now())
	if !ok {
		return ErrTOTPInvalid
	}
	sealed, err := s.vault.Seal(secretvault.TOTP, enrollment.UserID, enrollment.Secret)
	if err != nil {
		return err
	}
	return s.authRepo.EnrollTOTP(ctx, enrollment.UserID, sealed, step)
}
