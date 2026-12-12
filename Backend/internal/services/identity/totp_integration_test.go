package identity_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	handler "pay-langgan/internal/handlers/identity"
	"pay-langgan/internal/models"
	repo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/secretvault"
	service "pay-langgan/internal/services/identity"
	"pay-langgan/internal/totp"
	"pay-langgan/internal/utils"
)

func TestSuperAdminTOTPPostgres(t *testing.T) {
	_, db, loaded := resetTestService(t)
	cfg := *loaded
	cfg.PaymentCredentialEncryptionKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	cfg.PaymentCredentialKeyVersion = 1
	cfg.PaymentCredentialPreviousKeys = ""
	cfg.SuperAdminTOTP = "required"
	ctx := context.Background()
	hash, _ := utils.HashPassword("super-password-1")
	const superID = "00000000-0000-4000-8000-0000000000aa"
	if _, err := db.Exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES($1,NULL,'Super','super@example.invalid',$2,'super_admin')`, superID, hash); err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(repo.NewAuthRepository(db), &cfg)
	login := func(password, code string) error {
		_, err := auth.Login(models.LoginRequest{Email: "super@example.invalid", Password: password, TOTPCode: code})
		return err
	}

	// Existing Super Admin without an authenticator.
	if err := login("super-password-1", ""); !errors.Is(err, service.ErrTOTPNotEnrolled) {
		t.Fatalf("required without enrolment: %v", err)
	}
	if err := login("wrong-password", ""); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("wrong password: %v", err)
	}
	optional := cfg
	optional.SuperAdminTOTP = "optional"
	if _, err := service.NewAuthService(repo.NewAuthRepository(db), &optional).Login(models.LoginRequest{Email: "super@example.invalid", Password: "super-password-1"}); err != nil {
		t.Fatalf("optional: %v", err)
	}

	// Enrolment stores nothing until a code proves the app has the secret.
	if _, err := auth.BeginSuperAdminTOTP("admin@example.invalid"); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("enrolled a business admin: %v", err)
	}
	enrollment, err := auth.BeginSuperAdminTOTP("Super@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	now := totp.Step(time.Now())
	if err = auth.FinishSuperAdminTOTP(ctx, enrollment, "000000"); !errors.Is(err, service.ErrTOTPInvalid) && totp.Code(enrollment.Secret, now) != "000000" {
		t.Fatalf("wrong enrolment code: %v", err)
	}
	if err = auth.FinishSuperAdminTOTP(ctx, enrollment, totp.Code(enrollment.Secret, now)); err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	if err = db.Get(&sealed, `SELECT totp_secret FROM users WHERE id=$1`, superID); err != nil || bytes.Contains(sealed, enrollment.Secret) || secretvault.Describe(sealed) != "v1" {
		t.Fatalf("stored secret: %x %v", sealed, err)
	}

	if err = login("super-password-1", ""); !errors.Is(err, service.ErrTOTPRequired) {
		t.Fatalf("no code: %v", err)
	}
	if err = login("wrong-password", totp.Code(enrollment.Secret, now+1)); !errors.Is(err, utils.ErrUnauthorized) || errors.Is(err, service.ErrTOTPInvalid) {
		t.Fatalf("wrong password with a code: %v", err)
	}
	// The enrolment code was used; the next one works once.
	if err = login("super-password-1", totp.Code(enrollment.Secret, now)); !errors.Is(err, service.ErrTOTPInvalid) {
		t.Fatalf("enrolment code reused: %v", err)
	}
	next := totp.Code(enrollment.Secret, now+1)
	if err = login("super-password-1", next); err != nil {
		t.Fatalf("valid code: %v", err)
	}
	if err = login("super-password-1", next); !errors.Is(err, service.ErrTOTPInvalid) {
		t.Fatalf("replayed code: %v", err)
	}

	// Recovery: a new authenticator replaces the old one.
	recovery, err := auth.BeginSuperAdminTOTP("super@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.FinishSuperAdminTOTP(ctx, recovery, totp.Code(recovery.Secret, now-1)); err != nil {
		t.Fatal(err)
	}
	if totp.Code(enrollment.Secret, now) != totp.Code(recovery.Secret, now) {
		if err = login("super-password-1", totp.Code(enrollment.Secret, now)); !errors.Is(err, service.ErrTOTPInvalid) {
			t.Fatalf("old authenticator still works: %v", err)
		}
	}
	if err = login("super-password-1", totp.Code(recovery.Secret, now)); err != nil {
		t.Fatalf("new authenticator: %v", err)
	}

	// A sensitive console change asks for a fresh code, accepted once.
	confirmCode := totp.Code(recovery.Secret, now+1)
	if err = auth.ConfirmSuperAdminTOTP(ctx, superID, ""); !errors.Is(err, service.ErrTOTPRequired) {
		t.Fatalf("confirm without a code: %v", err)
	}
	if err = auth.ConfirmSuperAdminTOTP(ctx, superID, confirmCode); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err = auth.ConfirmSuperAdminTOTP(ctx, superID, confirmCode); !errors.Is(err, service.ErrTOTPInvalid) {
		t.Fatalf("confirm code reused: %v", err)
	}
	if err = auth.ConfirmSuperAdminTOTP(ctx, "00000000-0000-4000-8000-000000000001", confirmCode); !errors.Is(err, service.ErrTOTPInvalid) {
		t.Fatalf("a business admin confirmed: %v", err)
	}

	// A secret copied to another user does not open.
	const otherID = "00000000-0000-4000-8000-0000000000bb"
	if _, err = db.Exec(`INSERT INTO users(id,business_id,name,email,password,role,totp_secret,totp_enabled_at) VALUES($1,NULL,'Copy','copy@example.invalid',$2,'super_admin',$3,NOW())`, otherID, hash, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err = auth.Login(models.LoginRequest{Email: "copy@example.invalid", Password: "super-password-1", TOTPCode: totp.Code(enrollment.Secret, now+1)}); err == nil || errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("copied secret: %v", err)
	}
	if _, err = db.Exec(`UPDATE users SET totp_secret=$2,totp_enabled_at=NOW() WHERE id=$1`, "00000000-0000-4000-8000-000000000001", sealed); err == nil {
		t.Fatal("a business admin got a TOTP secret")
	}

	// Business users sign in without a code.
	if _, err = auth.Login(models.LoginRequest{Email: "other@example.invalid", Password: "old-password"}); err != nil {
		t.Fatalf("business admin: %v", err)
	}

	// The login page learns that a code is needed from HTTP 428.
	h := handler.NewAuthHandler(auth)
	e := echo.New()
	call := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.77:4000"
		rec := httptest.NewRecorder()
		if err := h.Login(e.NewContext(req, rec)); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	if rec := call(`{"email":"super@example.invalid","password":"super-password-1"}`); rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("no code: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(`{"email":"super@example.invalid","password":"super-password-1","totp_code":"12"}`); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Kode autentikator") {
		t.Fatalf("bad code: %d %s", rec.Code, rec.Body.String())
	}
	if _, err = db.Exec(`UPDATE users SET totp_secret=NULL,totp_enabled_at=NULL WHERE id=$1`, superID); err != nil {
		t.Fatal(err)
	}
	if rec := call(`{"email":"super@example.invalid","password":"super-password-1"}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "enroll-totp") {
		t.Fatalf("not enrolled: %d %s", rec.Code, rec.Body.String())
	}
}
