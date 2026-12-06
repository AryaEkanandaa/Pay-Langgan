package config

import (
	"strings"
	"testing"
	"time"
)

// clearWorkerEnv unsets every variable loadWorker reads.
func clearWorkerEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"WORKER_DB_MAX_OPEN_CONNS", "BILLING_INTERVAL", "BILLING_BATCH_TIMEOUT", "BILLING_BATCH_LIMIT"} {
		t.Setenv(key, "")
	}
	for _, job := range []string{"RENEWAL", "EMAIL", "PAYMENTS", "PLATFORM", "RETENTION"} {
		for _, field := range []string{"INTERVAL", "TIMEOUT", "LIMIT"} {
			t.Setenv("WORKER_"+job+"_"+field, "")
		}
	}
}

func TestWorkerDefaults(t *testing.T) {
	clearWorkerEnv(t)
	w := loadWorker()
	if len(w.problems()) != 0 || len(w.warnings()) != 0 {
		t.Fatalf("defaults must be valid: %v %v", w.problems(), w.warnings())
	}
	if w.Effective().MaxOpenConns != 10 || w.Renewal != DefaultWorker.Renewal || w.Email != DefaultWorker.Email ||
		w.Payments != DefaultWorker.Payments || w.Platform != DefaultWorker.Platform ||
		w.Retention != (WorkerJob{Interval: 24 * time.Hour, Timeout: 30 * time.Minute, Limit: 500}) {
		t.Fatalf("unexpected defaults: %+v", w)
	}
}

func TestWorkerReadsEveryJob(t *testing.T) {
	clearWorkerEnv(t)
	t.Setenv("WORKER_DB_MAX_OPEN_CONNS", "16")
	t.Setenv("WORKER_RENEWAL_INTERVAL", "2m")
	t.Setenv("WORKER_RENEWAL_LIMIT", "500")
	t.Setenv("WORKER_EMAIL_INTERVAL", "10s")
	t.Setenv("WORKER_EMAIL_LIMIT", "50")
	t.Setenv("WORKER_PAYMENTS_TIMEOUT", "5m")
	t.Setenv("WORKER_PLATFORM_LIMIT", "200")
	t.Setenv("WORKER_RETENTION_INTERVAL", "12h")
	t.Setenv("WORKER_RETENTION_LIMIT", "1000")
	w := loadWorker()
	if p := w.problems(); len(p) != 0 {
		t.Fatal(p)
	}
	if w.MaxOpenConns != 16 || w.Renewal.Interval != 2*time.Minute || w.Renewal.Limit != 500 || w.Renewal.Timeout != 30*time.Second ||
		w.Email.Interval != 10*time.Second || w.Email.Limit != 50 || w.Payments.Timeout != 5*time.Minute || w.Platform.Limit != 200 ||
		w.Retention.Interval != 12*time.Hour || w.Retention.Limit != 1000 {
		t.Fatalf("settings not read: %+v", w)
	}
	if (&Config{Worker: w}).EmailBatchLimit() != 50 {
		t.Fatal("email batch limit must follow WORKER_EMAIL_LIMIT")
	}
}

func TestWorkerInvalidValuesAreReportedAndReplaced(t *testing.T) {
	for _, tt := range []struct{ key, value, problem string }{
		{"WORKER_DB_MAX_OPEN_CONNS", "1", "WORKER_DB_MAX_OPEN_CONNS"},
		{"WORKER_DB_MAX_OPEN_CONNS", "many", "WORKER_DB_MAX_OPEN_CONNS"},
		{"WORKER_RENEWAL_INTERVAL", "nope", "WORKER_RENEWAL_INTERVAL"},
		{"WORKER_RENEWAL_INTERVAL", "0s", "WORKER_RENEWAL_INTERVAL"},
		{"WORKER_RENEWAL_LIMIT", "10001", "WORKER_RENEWAL_LIMIT"},
		{"WORKER_EMAIL_INTERVAL", "100ms", "WORKER_EMAIL_INTERVAL"},
		{"WORKER_EMAIL_LIMIT", "0", "WORKER_EMAIL_LIMIT"},
		{"WORKER_PAYMENTS_TIMEOUT", "-1s", "WORKER_PAYMENTS_TIMEOUT"},
		{"WORKER_PAYMENTS_INTERVAL", "1s", "WORKER_PAYMENTS_INTERVAL"},
		{"WORKER_PLATFORM_TIMEOUT", "2h", "WORKER_PLATFORM_TIMEOUT"},
		{"WORKER_PLATFORM_LIMIT", "abc", "WORKER_PLATFORM_LIMIT"},
		{"BILLING_BATCH_LIMIT", "0", "WORKER_RENEWAL_LIMIT"},
		{"WORKER_RETENTION_INTERVAL", "30s", "WORKER_RETENTION_INTERVAL"},
		{"WORKER_RETENTION_LIMIT", "10001", "WORKER_RETENTION_LIMIT"},
	} {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			clearWorkerEnv(t)
			t.Setenv(tt.key, tt.value)
			w := loadWorker()
			problems := strings.Join(w.problems(), "; ")
			if !strings.Contains(problems, tt.problem) || strings.Count(problems, "WORKER_") != 1 {
				t.Fatalf("problems = %q, want only %s", problems, tt.problem)
			}
			e := w.Effective()
			if len(e.problems()) != 0 {
				t.Fatalf("effective settings still invalid: %v", e.problems())
			}
		})
	}
}

func TestWorkerLegacyBillingVariables(t *testing.T) {
	clearWorkerEnv(t)
	t.Setenv("BILLING_INTERVAL", "5s")
	t.Setenv("BILLING_BATCH_TIMEOUT", "1m")
	t.Setenv("BILLING_BATCH_LIMIT", "20")
	t.Setenv("WORKER_RENEWAL_LIMIT", "40") // the new name wins
	w := loadWorker()
	if w.Renewal != (WorkerJob{Interval: 5 * time.Second, Timeout: time.Minute, Limit: 40}) {
		t.Fatalf("renewal = %+v", w.Renewal)
	}
	warnings := strings.Join(w.warnings(), "; ")
	if !strings.Contains(warnings, "BILLING_INTERVAL is deprecated; use WORKER_RENEWAL_INTERVAL") ||
		!strings.Contains(warnings, "BILLING_BATCH_TIMEOUT is deprecated; use WORKER_RENEWAL_TIMEOUT") ||
		strings.Contains(warnings, "BILLING_BATCH_LIMIT") {
		t.Fatalf("warnings = %q", warnings)
	}
}

func TestValidateWorker(t *testing.T) {
	cfg := validProductionConfig()
	cfg.Worker = DefaultWorker
	if warnings, err := cfg.ValidateWorker(); err != nil || len(warnings) != 0 {
		t.Fatalf("valid production worker config: %v %v", warnings, err)
	}
	cfg.Worker.Email.Limit = 0
	cfg.RLSWorkerDBPassword = ""
	_, err := cfg.ValidateWorker()
	if err == nil || !strings.Contains(err.Error(), "WORKER_EMAIL_LIMIT") || !strings.Contains(err.Error(), "RLS_WORKER_DB_USER") {
		t.Fatalf("production must refuse invalid worker settings: %v", err)
	}
	cfg.AppEnv = "development"
	warnings, err := cfg.ValidateWorker()
	if err != nil || !strings.Contains(strings.Join(warnings, "; "), "WORKER_EMAIL_LIMIT") {
		t.Fatalf("outside production problems are warnings: %v %v", warnings, err)
	}
	if cfg.EmailBatchLimit() != DefaultWorker.Email.Limit {
		t.Fatal("an invalid email limit falls back to the default")
	}
	// A deprecated variable is a warning even in production.
	cfg = validProductionConfig()
	cfg.Worker = DefaultWorker
	cfg.Worker.legacyBilling = []string{"BILLING_INTERVAL"}
	if warnings, err := cfg.ValidateWorker(); err != nil || len(warnings) != 1 {
		t.Fatalf("deprecated variable: %v %v", warnings, err)
	}
}
