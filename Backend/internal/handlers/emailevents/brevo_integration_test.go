package emailevents

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/suppression"
)

// Explicit opt-in; only a unique temporary schema is modified. Uses Backend/.env.
func TestBrevoWebhookPostgres(t *testing.T) {
	if os.Getenv("BILLING_INTEGRATION") != "1" {
		t.Skip("set BILLING_INTEGRATION=1 for isolated PostgreSQL tests")
	}
	_ = godotenv.Load("../../../.env")
	cfg := config.Load()
	schema := fmt.Sprintf("brevo_test_%d", time.Now().UnixNano())
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s", cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal("connect:", err)
	}
	defer db.Close()
	// One connection, so SET ROLE below applies to the handler's queries.
	db.SetMaxOpenConns(1)
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema))
	defer func() {
		if _, err := db.Exec("RESET ROLE"); err != nil {
			t.Error(err)
		}
		if _, err := db.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	files, err := filepath.Glob("../../../../Migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations missing", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	exec("GRANT USAGE ON SCHEMA " + pq.QuoteIdentifier(schema) + " TO paylanggan_worker")
	exec("SET ROLE paylanggan_worker")

	h := &Handler{Service: suppression.NewService(db, "", "test-token")}
	e := echo.New()
	e.POST("/webhook", h.Brevo)
	send := func(token, body string, want int) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		e.ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Fatalf("%s: status %d, want %d: %s", body, recorder.Code, want, recorder.Body)
		}
	}
	send("wrong", `{"event":"hard_bounce","email":"wrong@example.com"}`, http.StatusUnauthorized)
	send("test-token", `not json`, http.StatusBadRequest)
	send("test-token", `{"event":"soft_bounce","email":"soft@example.com"}`, http.StatusNoContent)
	send("test-token", `{"event":"hard_bounce","email":"Hard@Example.com"}`, http.StatusNoContent)
	// Brevo may send the same event again, and a complaint is never downgraded.
	send("test-token", `{"event":"hard_bounce","email":"hard@example.com"}`, http.StatusNoContent)
	send("test-token", `{"event":"spam","email":"spam@example.com"}`, http.StatusNoContent)
	send("test-token", `{"event":"hard_bounce","email":"spam@example.com"}`, http.StatusNoContent)

	var got []string
	if err := db.Select(&got, `SELECT email||' '||reason||' '||source FROM email_suppressions ORDER BY email`); err != nil {
		t.Fatal(err)
	}
	if want := "hard@example.com bounce brevo, spam@example.com complaint brevo"; strings.Join(got, ", ") != want {
		t.Fatalf("suppressions: %v", got)
	}
}
