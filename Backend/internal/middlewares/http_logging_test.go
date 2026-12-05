package middlewares

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestRequestLoggerRedactsTokens(t *testing.T) {
	token := strings.Repeat("t", 43)
	var out bytes.Buffer
	e := echo.New()
	e.Use(requestLogger(&out))
	e.GET("/api/v1/checkout/:token", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })
	e.GET("/api/v1/invoice-emails/:token", func(c echo.Context) error {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	})
	for _, target := range []string{
		"/api/v1/checkout/" + token + "?coupon_code=SECRETCODE",
		"/api/v1/invoice-emails/" + token,
	} {
		e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}
	logged := out.String()
	if strings.Contains(logged, token) || strings.Contains(logged, "SECRETCODE") {
		t.Fatalf("secret in request log: %s", logged)
	}
	lines := strings.Split(strings.TrimSpace(logged), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 log lines, got %q", logged)
	}
	var first, second accessLogLine
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if first.URI != "/api/v1/checkout/REDACTED?coupon_code=REDACTED" || first.Status != 204 || first.Method != "GET" {
		t.Fatalf("first line: %+v", first)
	}
	if second.URI != "/api/v1/invoice-emails/REDACTED" || second.Status != 404 || second.Error == "" {
		t.Fatalf("second line: %+v", second)
	}
}

func TestSecurityHeaders(t *testing.T) {
	for _, production := range []bool{false, true} {
		e := echo.New()
		e.Use(SecurityHeaders(production))
		e.GET("/api/v1/data", func(c echo.Context) error { return c.JSON(http.StatusOK, map[string]bool{"ok": true}) })
		e.GET("/public-assets/logo.png", func(c echo.Context) error { return c.Blob(http.StatusOK, "image/png", []byte{1}) })
		// A handler serving its own page keeps its stricter policy.
		e.GET("/page", func(c echo.Context) error {
			c.Response().Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
			return c.HTML(http.StatusOK, "<p>ok</p>")
		})
		get := func(path string) http.Header {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			return rec.Header()
		}
		api := get("/api/v1/data")
		if api.Get("X-Content-Type-Options") != "nosniff" || api.Get("Referrer-Policy") != "no-referrer" ||
			api.Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" || api.Get("X-Frame-Options") != "DENY" {
			t.Fatalf("API headers: %v", api)
		}
		if hsts := api.Get("Strict-Transport-Security"); (hsts != "") != production {
			t.Fatalf("production=%v HSTS=%q", production, hsts)
		}
		if csp := get("/public-assets/logo.png").Get("Content-Security-Policy"); csp != "frame-ancestors 'none'" {
			t.Fatalf("asset CSP: %q", csp)
		}
		if csp := get("/page").Get("Content-Security-Policy"); !strings.Contains(csp, "style-src 'unsafe-inline'") {
			t.Fatalf("handler CSP replaced: %q", csp)
		}
	}
}
