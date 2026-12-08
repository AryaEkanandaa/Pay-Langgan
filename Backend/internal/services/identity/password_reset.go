package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/mail"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"pay-langgan/internal/models"
	identityrepo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/emailrender"
	"pay-langgan/internal/services/mailer"
	"pay-langgan/internal/utils"
)

// The queue stores a random nonce, not the bearer token. Only the server with
// JWT_SECRET can reconstruct the HMAC token for delivery. Verification uses SHA256.
func resetToken(secret string, nonce []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("paylanggan-password-reset-v1:"))
	mac.Write(nonce)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *AuthService) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 100 {
		return utils.ErrBadRequest
	}
	if s.cfg.EmailDeliveryMode != "smtp" && s.cfg.EmailDeliveryMode != "preview" {
		return fmt.Errorf("password reset email is unavailable")
	}
	if _, err = s.resetBaseURL(); err != nil {
		return err
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	token := resetToken(s.cfg.JWTSecret, nonce)
	hash := sha256.Sum256([]byte(token))
	return s.authRepo.QueuePasswordReset(ctx, email, hash[:], nonce)
}

func (s *AuthService) ResetPassword(ctx context.Context, token, password, confirmation string) error {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || len(token) != 43 {
		return utils.ErrBadRequest
	}
	if password != confirmation || ValidateNewPassword(password) != nil {
		return utils.ErrBadRequest
	}
	hash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}
	tokenHash := sha256.Sum256([]byte(token))
	return s.authRepo.ConsumePasswordReset(ctx, tokenHash[:], hash)
}

// VerifySession accepts a request whose token belongs to a live session of
// an active user with the current password version. A token without a
// session id (issued before sessions were recorded) is refused.
func (s *AuthService) VerifySession(ctx context.Context, userID, sessionID string, version int) error {
	if _, err := uuid.Parse(sessionID); err != nil {
		return utils.ErrUnauthorized
	}
	state, err := s.authRepo.SessionState(ctx, userID, sessionID)
	if err != nil {
		return err
	}
	if !state.Live || state.PasswordVersion != version {
		return utils.ErrUnauthorized
	}
	if state.BusinessStatus == models.BusinessStatusSuspended {
		return ErrBusinessSuspended
	}
	return nil
}

func (s *AuthService) resetBaseURL() (string, error) {
	u, err := url.Parse(s.cfg.AppPublicURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid APP_PUBLIC_URL")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(s.cfg.EmailDeliveryMode == "preview" && local && u.Scheme == "http") {
		return "", fmt.Errorf("password reset requires public HTTPS APP_PUBLIC_URL")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// resetLinkMinutes is the lifetime of a reset link (expires_at default).
const resetLinkMinutes = 15

// platformBrand is the renderer brand of platform (non-business) emails.
var platformBrand = map[string]string{"name": "PayLanggan", "brandColor": "#3B4EFF"}

// RunPasswordResetBatch sends up to cfg.EmailBatchLimit() queued password
// reset emails (WORKER_EMAIL_LIMIT, default 20).
func (s *AuthService) RunPasswordResetBatch(ctx context.Context) error {
	if s.cfg.EmailDeliveryMode == "disabled" {
		return nil
	}
	base, err := s.resetBaseURL()
	if err != nil {
		return err
	}
	if err = s.authRepo.CleanPasswordResets(ctx); err != nil {
		return err
	}
	for i := 0; i < s.cfg.EmailBatchLimit() && ctx.Err() == nil; i++ {
		job, err := s.authRepo.ClaimPasswordReset(ctx)
		if err != nil || job == nil {
			return err
		}
		if err = s.deliverPasswordReset(ctx, base, job); err != nil {
			return err
		}
	}
	return nil
}

func (s *AuthService) deliverPasswordReset(ctx context.Context, base string, job *identityrepo.PasswordResetJob) error {
	token := resetToken(s.cfg.JWTSecret, job.Nonce)
	hash := sha256.Sum256([]byte(token))
	if len(job.Nonce) != 32 || !hmac.Equal(hash[:], job.TokenHash) {
		return s.authRepo.RetryPasswordReset(ctx, job, delivery.Permanent("token_invalid", fmt.Errorf("reset nonce does not match its hash")))
	}
	if suppressed, err := s.authRepo.RecipientSuppressed(ctx, job.Recipient); err != nil {
		return s.authRepo.RetryPasswordReset(ctx, job, err)
	} else if suppressed {
		return s.authRepo.CancelPasswordReset(ctx, job, "recipient_suppressed")
	}
	link := base + "/reset-password#token=" + url.QueryEscape(token)
	rendered, err := emailrender.AccessLink(ctx, s.cfg, "password-reset", platformBrand, job.Recipient, link, resetLinkMinutes)
	if err != nil {
		return s.authRepo.RetryPasswordReset(ctx, job, err)
	}
	if ctx.Err() != nil {
		return s.authRepo.ReleasePasswordReset(ctx, job)
	}
	status, err := delivery.Send(ctx, s.cfg, fmt.Sprintf("password-reset-%s.html", job.ID), mailer.Message{
		To: job.Recipient, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text,
		MessageID: "password-reset-" + job.ID, FromName: delivery.SenderName(s.cfg, ""),
	})
	if err != nil {
		return s.authRepo.RetryPasswordReset(ctx, job, err)
	}
	return s.authRepo.FinishPasswordReset(ctx, job, status)
}
