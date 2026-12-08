package middlewares

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestRequirePlatformWritable(t *testing.T) {
	status := "inactive"
	lookups := 0
	mw := RequirePlatformWritable(func(context.Context, string) (string, error) {
		lookups++
		return status, nil
	})
	run := func(method, path, role string) *httptest.ResponseRecorder {
		e := echo.New()
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPath(path)
		c.Set("role", role)
		c.Set("business_id", "b1")
		_ = mw(func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })(c)
		return rec
	}
	cases := []struct {
		method, path, role string
		want               int
	}{
		{http.MethodGet, "/api/v1/customers", "admin", http.StatusNoContent},
		{http.MethodPost, "/api/v1/customers", "admin", http.StatusForbidden},
		{http.MethodDelete, "/api/v1/plans/:id", "sales", http.StatusForbidden},
		{http.MethodPost, "/api/v1/platform/subscription/checkout", "admin", http.StatusNoContent},
		{http.MethodPost, "/api/v1/logout", "finance", http.StatusNoContent},
		{http.MethodPost, "/api/v1/invoice-appearance/preview", "admin", http.StatusNoContent},
		{http.MethodPost, "/api/v1/admin/businesses/:id/suspend", "super_admin", http.StatusNoContent},
	}
	for _, tc := range cases {
		rec := run(tc.method, tc.path, tc.role)
		if rec.Code != tc.want {
			t.Fatalf("%s %s as %s: %d, want %d", tc.method, tc.path, tc.role, rec.Code, tc.want)
		}
		if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"error":"platform_inactive"`) {
			t.Fatalf("refusal without error code: %s", rec.Body.String())
		}
	}
	status = "past_due"
	if rec := run(http.MethodPost, "/api/v1/customers", "admin"); rec.Code != http.StatusNoContent {
		t.Fatalf("grace period refused a write: %d", rec.Code)
	}
	if lookups != 3 {
		t.Fatalf("status looked up %d times, want only for tenant writes (3)", lookups)
	}
}
