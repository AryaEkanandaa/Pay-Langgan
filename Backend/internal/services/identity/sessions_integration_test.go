package identity_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	handler "pay-langgan/internal/handlers/identity"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	repo "pay-langgan/internal/repositories/identity"
	service "pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"
)

// Run with AUTH_INTEGRATION=1.
func TestSessionsPerDevicePostgres(t *testing.T) {
	_, db, cfg := resetTestService(t)
	const (
		userID     = "00000000-0000-4000-8000-000000000001"
		businessID = "09d26f49-bfa1-5f47-8a40-0c9b9cbce64e"
	)
	ctx := context.Background()
	// Sign-in and sign-out run on the identity pool, session checks on the
	// tenant pool, as in the API.
	identity := service.NewAuthService(repo.NewAuthRepository(rolePool(t, db, "paylanggan_identity", "")), cfg)
	tenantDB := rolePool(t, db, "paylanggan_tenant", businessID)
	tenant := service.NewAuthService(repo.NewAuthRepository(tenantDB), cfg)

	login := func() *utils.JWTClaims {
		t.Helper()
		res, err := identity.Login(models.LoginRequest{Email: "admin@example.invalid", Password: "old-password"})
		if err != nil {
			t.Fatal(err)
		}
		claims, err := utils.ParseToken(cfg.JWTSecret, res.Token)
		if err != nil || claims.SessionID == "" {
			t.Fatalf("token without session: %+v %v", claims, err)
		}
		return claims
	}
	laptop, phone := login(), login()
	if laptop.SessionID == phone.SessionID {
		t.Fatal("two sign-ins share a session")
	}
	verify := func(c *utils.JWTClaims) error {
		return tenant.VerifySession(ctx, c.UserID, c.SessionID, c.PasswordVersion)
	}
	if verify(laptop) != nil || verify(phone) != nil {
		t.Fatal("fresh sessions refused")
	}
	if err := tenant.VerifySession(ctx, userID, "", laptop.PasswordVersion); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("token without sid accepted: %v", err)
	}
	if err := tenant.VerifySession(ctx, "00000000-0000-4000-8000-000000000002", laptop.SessionID, laptop.PasswordVersion); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("session accepted for another user: %v", err)
	}
	if _, err := tenantDB.Exec(`INSERT INTO user_sessions(user_id,expires_at) VALUES($1,NOW()+INTERVAL '1 hour')`, userID); err == nil {
		t.Fatal("tenant pool may create sessions")
	}

	// Sign out of this device only.
	if err := identity.Logout(ctx, userID, laptop.SessionID, false); err != nil {
		t.Fatal(err)
	}
	if err := verify(laptop); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("signed-out session accepted: %v", err)
	}
	if err := verify(phone); err != nil {
		t.Fatalf("other device signed out: %v", err)
	}
	// Signing out again, or with a malformed id, is harmless.
	if identity.Logout(ctx, userID, laptop.SessionID, false) != nil || identity.Logout(ctx, userID, "not-a-uuid", false) != nil {
		t.Fatal("repeated sign-out failed")
	}

	// Sign out of every device.
	tablet := login()
	if err := identity.Logout(ctx, userID, tablet.SessionID, true); err != nil {
		t.Fatal(err)
	}
	if verify(phone) == nil || verify(tablet) == nil {
		t.Fatal("sign-out of all devices left a session")
	}

	// Over HTTP: POST /logout ends the token's session.
	h := handler.NewAuthHandler(identity)
	e := echo.New()
	auth := []echo.MiddlewareFunc{middlewares.JWTAuth(cfg.JWTSecret, func(echo.Context) bool { return false }), h.RequireCurrentSession}
	e.GET("/me", h.Me, auth...)
	e.POST("/logout", h.Logout, auth...)
	server := httptest.NewServer(e)
	defer server.Close()
	res, err := identity.Login(models.LoginRequest{Email: "admin@example.invalid", Password: "old-password"})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) int {
		t.Helper()
		req, _ := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+res.Token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if code := call(http.MethodGet, "/me", ""); code != http.StatusOK {
		t.Fatalf("me before logout: %d", code)
	}
	if code := call(http.MethodPost, "/logout", ""); code != http.StatusOK {
		t.Fatalf("logout: %d", code)
	}
	if code := call(http.MethodGet, "/me", ""); code != http.StatusUnauthorized {
		t.Fatalf("me after logout: %d", code)
	}
}
