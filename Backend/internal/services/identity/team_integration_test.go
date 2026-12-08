package identity_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v4"
	handler "pay-langgan/internal/handlers/identity"
	"pay-langgan/internal/models"
	repo "pay-langgan/internal/repositories/identity"
	service "pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"
)

const (
	teamBusiness = "09d26f49-bfa1-5f47-8a40-0c9b9cbce64e"
	teamAdmin    = "00000000-0000-4000-8000-000000000001"
	teamAdmin2   = "00000000-0000-4000-8000-000000000002"
	teamSales    = "00000000-0000-4000-8000-000000000003"
	otherBizUser = "00000000-0000-4000-8000-000000000009"
)

// Run with AUTH_INTEGRATION=1 (uses an isolated schema, like the reset tests).
func TestTeamMemberGuardsPostgres(t *testing.T) {
	auth, db, _ := resetTestService(t)
	ctx := context.Background()
	hash, _ := utils.HashPassword("old-password")
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other Biz')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES
		('`+teamSales+`','`+teamBusiness+`','Ayu','ayu@example.invalid',$1,'sales'),
		('`+otherBizUser+`','262acc66-6817-5440-bee6-6a5fbe4a2aba','Luar','luar@example.invalid',$1,'sales')`, hash); err != nil {
		t.Fatal(err)
	}
	users := service.NewUserService(repo.NewUserRepository(db))

	if _, err := users.ChangeRole(ctx, teamBusiness, teamAdmin, teamAdmin, "sales"); !errors.Is(err, repo.ErrMemberSelf) {
		t.Fatalf("self role change: %v", err)
	}
	if _, err := users.Deactivate(ctx, teamBusiness, teamAdmin, teamAdmin); !errors.Is(err, repo.ErrMemberSelf) {
		t.Fatalf("self deactivate: %v", err)
	}
	if _, err := users.ChangeRole(ctx, teamBusiness, teamAdmin, teamSales, "owner"); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("invalid role: %v", err)
	}
	if _, err := users.ChangeRole(ctx, teamBusiness, teamAdmin, teamSales, "sales"); !errors.Is(err, repo.ErrMemberSameRole) {
		t.Fatalf("same role: %v", err)
	}
	if _, err := users.ChangeRole(ctx, teamBusiness, teamAdmin, otherBizUser, "finance"); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("member of another business: %v", err)
	}
	var otherRole string
	db.Get(&otherRole, `SELECT role FROM users WHERE id=$1`, otherBizUser)
	if otherRole != "sales" {
		t.Fatal("member of another business was changed")
	}

	// Role change: the member's old token (old role) is rejected.
	salesLogin, err := auth.Login(models.LoginRequest{Email: "ayu@example.invalid", Password: "old-password"})
	if err != nil {
		t.Fatal(err)
	}
	oldClaims, _ := utils.ParseToken("test-only-password-reset-secret", salesLogin.Token)
	updated, err := users.ChangeRole(ctx, teamBusiness, teamAdmin, teamSales, "finance")
	if err != nil || updated.Role != "finance" || !updated.Active {
		t.Fatalf("change role: %+v %v", updated, err)
	}
	if err = auth.VerifySession(ctx, teamSales, oldClaims.SessionID, oldClaims.PasswordVersion); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("token with the old role still accepted: %v", err)
	}

	// Revoke: login and the old token are both refused.
	salesLogin, err = auth.Login(models.LoginRequest{Email: "ayu@example.invalid", Password: "old-password"})
	if err != nil {
		t.Fatal(err)
	}
	oldClaims, _ = utils.ParseToken("test-only-password-reset-secret", salesLogin.Token)
	revoked, err := users.Deactivate(ctx, teamBusiness, teamAdmin, teamSales)
	if err != nil || revoked.Active || revoked.DeactivatedAt == nil {
		t.Fatalf("deactivate: %+v %v", revoked, err)
	}
	if err = auth.VerifySession(ctx, teamSales, oldClaims.SessionID, oldClaims.PasswordVersion); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("revoked token still accepted: %v", err)
	}
	if _, err = auth.Login(models.LoginRequest{Email: "ayu@example.invalid", Password: "old-password"}); !errors.Is(err, service.ErrAccessRevoked) {
		t.Fatalf("revoked member could log in: %v", err)
	}
	if _, err = auth.Login(models.LoginRequest{Email: "ayu@example.invalid", Password: "wrong-password"}); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("wrong password for revoked member: %v", err)
	}
	if _, err = users.Deactivate(ctx, teamBusiness, teamAdmin, teamSales); !errors.Is(err, repo.ErrMemberInactive) {
		t.Fatalf("revoke twice: %v", err)
	}
	if err = auth.RequestPasswordReset(ctx, "ayu@example.invalid"); err != nil {
		t.Fatal(err)
	}
	var resets int
	db.Get(&resets, `SELECT count(*) FROM password_reset_requests WHERE user_id=$1`, teamSales)
	if resets != 0 {
		t.Fatal("password reset queued for a revoked member")
	}

	// Audit entries are written with the actor.
	var logged []string
	db.Select(&logged, `SELECT action FROM audit_logs WHERE user_id=$1 AND entity_id=$2 ORDER BY id`, teamAdmin, teamSales)
	if strings.Join(logged, ",") != "change_user_role,deactivate_user" && strings.Join(logged, ",") != "deactivate_user,change_user_role" {
		t.Fatalf("audit entries: %v", logged)
	}

	// Two admins demoting each other at the same time: exactly one succeeds
	// and the business keeps an active admin.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, pair := range [][2]string{{teamAdmin, teamAdmin2}, {teamAdmin2, teamAdmin}} {
		wg.Add(1)
		go func(i int, actor, target string) {
			defer wg.Done()
			_, errs[i] = users.ChangeRole(ctx, teamBusiness, actor, target, "sales")
		}(i, pair[0], pair[1])
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent demotions: %v / %v", errs[0], errs[1])
	}
	var admins int
	db.Get(&admins, `SELECT count(*) FROM users WHERE business_id=$1 AND role='admin' AND deactivated_at IS NULL`, teamBusiness)
	if admins != 1 {
		t.Fatalf("business has %d active admins", admins)
	}
}

func TestTeamMemberHandlerStatusPostgres(t *testing.T) {
	_, db, _ := resetTestService(t)
	if _, err := db.Exec(`INSERT INTO users(id,business_id,name,email,password,role) VALUES('` + teamSales + `','` + teamBusiness + `','Ayu','ayu@example.invalid','x','sales')`); err != nil {
		t.Fatal(err)
	}
	h := handler.NewUserHandler(service.NewUserService(repo.NewUserRepository(db)))
	e := echo.New()
	call := func(method, target, body string, fn echo.HandlerFunc, actor string) (int, string) {
		req := httptest.NewRequest(method, "/", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(target)
		c.Set("user_id", actor)
		c.Set("business_id", teamBusiness)
		c.Set("role", "admin")
		if err := fn(c); err != nil {
			t.Fatal(err)
		}
		return rec.Code, rec.Body.String()
	}
	if code, body := call(http.MethodPatch, teamAdmin, `{"role":"sales"}`, h.UpdateRole, teamAdmin); code != http.StatusForbidden || !strings.Contains(body, "akun Anda sendiri") {
		t.Fatalf("self change: %d %s", code, body)
	}
	if code, _ := call(http.MethodPatch, teamAdmin2, `{"role":"root"}`, h.UpdateRole, teamAdmin); code != http.StatusBadRequest {
		t.Fatalf("invalid role: %d", code)
	}
	if code, _ := call(http.MethodPost, teamAdmin2, ``, h.Deactivate, teamAdmin); code != http.StatusOK {
		t.Fatalf("deactivate other admin: %d", code)
	}
	// teamAdmin is now the last active admin: neither demoting nor revoking
	// them is allowed (here attempted by the revoked admin, e.g. with a token
	// issued before the revocation).
	if code, body := call(http.MethodPost, teamAdmin, ``, h.Deactivate, teamAdmin2); code != http.StatusConflict || !strings.Contains(body, "setidaknya satu admin aktif") {
		t.Fatalf("revoke last admin: %d %s", code, body)
	}
	if code, body := call(http.MethodPatch, teamAdmin, `{"role":"finance"}`, h.UpdateRole, teamAdmin2); code != http.StatusConflict || !strings.Contains(body, "setidaknya satu admin aktif") {
		t.Fatalf("demote last admin: %d %s", code, body)
	}
	// A revoked admin cannot change anyone else either.
	if code, body := call(http.MethodPatch, teamSales, `{"role":"finance"}`, h.UpdateRole, teamAdmin2); code != http.StatusForbidden || !strings.Contains(body, "admin aktif") {
		t.Fatalf("revoked admin acting: %d %s", code, body)
	}
	if code, body := call(http.MethodPost, teamAdmin2, ``, h.Deactivate, teamAdmin); code != http.StatusConflict || !strings.Contains(body, "sudah dicabut") {
		t.Fatalf("revoke twice: %d %s", code, body)
	}
}
