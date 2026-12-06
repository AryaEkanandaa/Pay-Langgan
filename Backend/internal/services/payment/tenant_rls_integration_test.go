package payment_test

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"pay-langgan/internal/config"
)

// Run with PAYMENT_INTEGRATION=1 against an isolated PostgreSQL database.
// SET LOCAL ROLE simulates the non-superuser account used by the application.
func TestTenantRLSIsolatesReadsAndWrites(t *testing.T) {
	db := paymentTestDB(t)
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other Business');
		INSERT INTO customers(id,business_id,name,email) VALUES ('00000000-0000-4000-8000-000000000002','262acc66-6817-5440-bee6-6a5fbe4a2aba','Other Customer','other@example.com')`); err != nil {
		t.Fatal(err)
	}
	role := fmt.Sprintf("rls_test_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE ROLE " + pq.QuoteIdentifier(role) + " NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP ROLE IF EXISTS " + pq.QuoteIdentifier(role)) })
	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("GRANT USAGE ON SCHEMA " + pq.QuoteIdentifier(schema) + " TO " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA " + pq.QuoteIdentifier(schema) + " TO " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA " + pq.QuoteIdentifier(schema) + " TO " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("GRANT EXECUTE ON FUNCTION " + pq.QuoteIdentifier(schema) + ".paylanggan_business_scope() TO " + pq.QuoteIdentifier(role)); err != nil {
		t.Fatal(err)
	}

	for _, scope := range []struct {
		name string
		want string
	}{
		{"unset", ""},
		{"b4e3c702-c7fa-595f-a950-3a764254372b", "Alya"},
		{"262acc66-6817-5440-bee6-6a5fbe4a2aba", "Other Customer"},
	} {
		t.Run(scope.name, func(t *testing.T) {
			tx, err := db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec("SET LOCAL ROLE " + pq.QuoteIdentifier(role)); err != nil {
				t.Fatal(err)
			}
			if scope.name != "unset" {
				if _, err := tx.Exec(`SELECT set_config('app.business_id',$1,true)`, scope.name); err != nil {
					t.Fatal(err)
				}
			}
			var names []string
			if err := tx.Select(&names, `SELECT name FROM customers ORDER BY id`); err != nil {
				t.Fatal(err)
			}
			if scope.want == "" && len(names) != 0 || scope.want != "" && (len(names) != 1 || names[0] != scope.want) {
				t.Fatalf("scope %q returned customers %v", scope.name, names)
			}
			var count int
			if err := tx.Get(&count, `SELECT count(*) FROM subscriptions`); err != nil {
				t.Fatal(err)
			}
			if scope.name == "b4e3c702-c7fa-595f-a950-3a764254372b" && count != 1 || scope.name != "b4e3c702-c7fa-595f-a950-3a764254372b" && count != 0 {
				t.Fatalf("scope %q returned %d subscriptions", scope.name, count)
			}
			if scope.name == "b4e3c702-c7fa-595f-a950-3a764254372b" {
				result, err := tx.Exec(`UPDATE customers SET name='Leaked' WHERE business_id='262acc66-6817-5440-bee6-6a5fbe4a2aba'`)
				if err != nil {
					t.Fatal(err)
				}
				if n, _ := result.RowsAffected(); n != 0 {
					t.Fatal("cross-business UPDATE modified a row")
				}
				_, err = tx.Exec(`INSERT INTO customers(business_id,name) VALUES ('262acc66-6817-5440-bee6-6a5fbe4a2aba','Forbidden')`)
				if err == nil {
					t.Fatal("cross-business INSERT succeeded")
				}
			}
		})
	}
	var untouched string
	if err := db.Get(&untouched, `SELECT name FROM customers WHERE business_id='262acc66-6817-5440-bee6-6a5fbe4a2aba'`); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if untouched != "Other Customer" {
		t.Fatalf("other business changed to %q", untouched)
	}
	// Verify that the lib/pq startup options apply both the role and the
	// business scope before the first pooled query runs.
	cfg := config.Load()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_tenant -c app.business_id=b4e3c702-c7fa-595f-a950-3a764254372b'",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema)
	scoped, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal("open a tenant-scoped connection:", err)
	}
	defer scoped.Close()
	var currentRole, currentScope string
	if err := scoped.QueryRow(`SELECT current_user,current_setting('app.business_id',true)`).Scan(&currentRole, &currentScope); err != nil {
		t.Fatal(err)
	}
	if currentRole != "paylanggan_tenant" || currentScope != "b4e3c702-c7fa-595f-a950-3a764254372b" {
		t.Fatalf("startup scope was role=%q business=%q", currentRole, currentScope)
	}
	var scopedCount int
	if err := scoped.Get(&scopedCount, `SELECT count(*) FROM customers`); err != nil || scopedCount != 1 {
		t.Fatalf("scoped pool saw %d customers: %v", scopedCount, err)
	}
	// Suppressions are platform-wide, but a business only sees addresses of
	// its own customers and can never lift a complaint.
	if _, err := db.Exec(`INSERT INTO email_suppressions(email,reason,source) VALUES
 ('alya@example.com','complaint','test'),('other@example.com','bounce','test'),('stranger@example.com','manual','test')`); err != nil {
		t.Fatal(err)
	}
	var visible []string
	if err := scoped.Select(&visible, `SELECT email FROM email_suppressions ORDER BY email`); err != nil || len(visible) != 1 || visible[0] != "alya@example.com" {
		t.Fatalf("tenant saw suppressions %v: %v", visible, err)
	}
	for _, email := range []string{"alya@example.com", "other@example.com", "stranger@example.com"} {
		result, err := scoped.Exec(`DELETE FROM email_suppressions WHERE email=$1`, email)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := result.RowsAffected(); n != 0 {
			t.Fatalf("tenant deleted the suppression of %s", email)
		}
	}
	if _, err := scoped.Exec(`INSERT INTO email_suppressions(email,reason,source) VALUES('new@example.com','manual','tenant')`); err == nil {
		t.Fatal("tenant inserted a suppression")
	}
}
