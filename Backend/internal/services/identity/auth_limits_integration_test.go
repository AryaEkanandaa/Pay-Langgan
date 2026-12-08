package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	handler "pay-langgan/internal/handlers/identity"
	"pay-langgan/internal/models"
	repo "pay-langgan/internal/repositories/identity"
	service "pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"
)

// rolePool connects to the test schema as one application role, the way the
// API pools do.
func rolePool(t *testing.T, db *database.DB, role, businessID string) *database.DB {
	t.Helper()
	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	options := "-c role=" + role
	if businessID != "" {
		options += " -c app.business_id=" + businessID
	}
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='%s'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, options)
	pool, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return &database.DB{DB: pool}
}

// Run with AUTH_INTEGRATION=1.
func TestLoginAndSignupLimitsPostgres(t *testing.T) {
	_, db, cfg := resetTestService(t)
	ctx := context.Background()
	identityDB := rolePool(t, db, "paylanggan_identity", "")
	auth := service.NewAuthService(repo.NewAuthRepository(identityDB), cfg)

	allow := func(ip, email string) bool {
		t.Helper()
		ok, err := auth.AllowLogin(ctx, ip, email)
		if err != nil {
			t.Fatalf("login limit through the identity role: %v", err)
		}
		return ok
	}
	// Ten attempts per address in 15 minutes, whatever the case or spacing.
	for i := 0; i < 10; i++ {
		if !allow("198.51.100.7", "admin@example.invalid") {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if allow("198.51.100.7", " ADMIN@example.invalid ") {
		t.Fatal("eleventh attempt for one address allowed")
	}
	if allow("203.0.113.9", "admin@example.invalid") {
		t.Fatal("another IP reset the address limit")
	}
	// Twenty attempts per IP a minute across addresses; 11 used above.
	for i := 0; i < 9; i++ {
		if !allow("198.51.100.7", fmt.Sprintf("guess%d@example.invalid", i)) {
			t.Fatalf("IP attempt %d refused", 12+i)
		}
	}
	if allow("198.51.100.7", "fresh@example.invalid") {
		t.Fatal("IP limit not applied across addresses")
	}
	if !allow("203.0.113.10", "other@example.invalid") {
		t.Fatal("unrelated IP and address refused")
	}

	for i := 0; i < 10; i++ {
		if ok, err := auth.AllowSignup(ctx, "198.51.100.8"); err != nil || !ok {
			t.Fatalf("signup %d: %v %v", i+1, ok, err)
		}
	}
	if ok, err := auth.AllowSignup(ctx, "198.51.100.8"); err != nil || ok {
		t.Fatalf("eleventh signup in an hour: %v %v", ok, err)
	}

	// Only hashes are stored.
	var plain int
	if err := db.Get(&plain, `SELECT COUNT(*) FROM checkout_rate_limits WHERE bucket_key LIKE '%example%' OR bucket_key LIKE '%198.51%'`); err != nil || plain != 0 {
		t.Fatalf("plain bucket keys stored: %d %v", plain, err)
	}

	// Handlers answer 429 with a message and Retry-After.
	h := handler.NewAuthHandler(auth)
	e := echo.New()
	call := func(fn echo.HandlerFunc, ip, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":4000"
		rec := httptest.NewRecorder()
		if err := fn(e.NewContext(req, rec)); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	if rec := call(h.Signup, "198.51.100.8", `{}`); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "Terlalu banyak percobaan") {
		t.Fatalf("signup over the limit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h.Login, "198.51.100.11", `{"email":"Admin@example.invalid","password":"wrong-password"}`); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("login over the address limit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h.Login, "198.51.100.11", `{"email":"other@example.invalid","password":"old-password"}`); rec.Code != http.StatusOK {
		t.Fatalf("login within the limits: %d %s", rec.Code, rec.Body.String())
	}

	// Unknown addresses and wrong passwords get the same answer.
	for _, email := range []string{"nobody@example.invalid", "other@example.invalid"} {
		if _, err := auth.Login(models.LoginRequest{Email: email, Password: "wrong-password"}); !errors.Is(err, utils.ErrUnauthorized) {
			t.Fatalf("login %s: %v", email, err)
		}
	}
}

// Run with AUTH_INTEGRATION=1.
func TestSignupAndStaffDuplicatesPostgres(t *testing.T) {
	_, db, cfg := resetTestService(t)
	auth := service.NewAuthService(repo.NewAuthRepository(rolePool(t, db, "paylanggan_identity", "")), cfg)
	signup := func(email, password string) error {
		_, err := auth.Signup(models.SignupRequest{BusinessName: "Toko", Name: "Pemilik", Email: email, Password: password})
		return err
	}

	if err := signup("Admin@Example.invalid", "password-baru"); !errors.Is(err, service.ErrEmailTaken) || !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("existing address: %v", err)
	}
	if err := signup("baru@example.invalid", "1234567"); !errors.Is(err, service.ErrPasswordLength) {
		t.Fatalf("seven characters: %v", err)
	}
	if err := signup("baru@example.invalid", strings.Repeat("a", 73)); !errors.Is(err, service.ErrPasswordLength) {
		t.Fatalf("73 bytes: %v", err)
	}

	// Two sign-ups racing for one address: one wins, the other gets the
	// same answer as a plain duplicate instead of a server error.
	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = signup("balapan@example.invalid", "password-baru")
		}(i)
	}
	wg.Wait()
	won := 0
	for _, err := range results {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, service.ErrEmailTaken):
			t.Fatalf("racing sign-up: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d racing sign-ups succeeded", won)
	}
	// The new business starts a 7-day PayLanggan trial on the default plan.
	var trial struct {
		Status string `db:"status"`
		Days   int    `db:"days"`
	}
	if err := db.Get(&trial, `SELECT s.status, round(extract(epoch FROM s.trial_ends_at - s.created_at)/86400)::int AS days
 FROM platform_subscriptions s JOIN users u ON u.business_id=s.business_id JOIN platform_plans p ON p.id=s.plan_id
 WHERE u.email='balapan@example.invalid' AND p.is_default`); err != nil || trial.Status != "trialing" || trial.Days != 7 {
		t.Fatalf("trial at sign-up: %+v %v", trial, err)
	}
	var businesses int
	if err := db.Get(&businesses, `SELECT COUNT(*) FROM businesses WHERE name='Toko'`); err != nil || businesses != 1 {
		t.Fatalf("losing sign-ups left businesses behind: %d %v", businesses, err)
	}

	// Staff: the tenant pool cannot see other businesses' accounts, but an
	// address used there is still a 409, not a 500.
	users := service.NewUserService(repo.NewUserRepository(rolePool(t, db, "paylanggan_tenant", teamBusiness)))
	staff := func(email, password string) error {
		_, err := users.CreateStaff(teamBusiness, models.CreateStaffRequest{Name: "Staf", Email: email, Password: password, Role: "sales"})
		return err
	}
	if err := staff("balapan@example.invalid", "password-baru"); !errors.Is(err, service.ErrEmailTaken) {
		t.Fatalf("address of another business: %v", err)
	}
	if err := staff("OTHER@example.invalid", "password-baru"); !errors.Is(err, service.ErrEmailTaken) {
		t.Fatalf("address in the same business: %v", err)
	}
	if err := staff("staf@example.invalid", "123456"); !errors.Is(err, service.ErrPasswordLength) {
		t.Fatalf("six characters for staff: %v", err)
	}
	if err := staff("staf@example.invalid", "pässwörd"); err != nil {
		t.Fatalf("eight characters, ten bytes: %v", err)
	}

	// The handler shows the message itself, without an error prefix.
	h := handler.NewUserHandler(users)
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Staf","email":"balapan@example.invalid","password":"password-baru","role":"sales"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("business_id", teamBusiness)
	if err := h.CreateStaff(c); err != nil {
		t.Fatal(err)
	}
	var body struct{ Message string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusConflict || body.Message != service.StaffEmailTakenMessage {
		t.Fatalf("staff duplicate response: %d %s", rec.Code, rec.Body.String())
	}
}
