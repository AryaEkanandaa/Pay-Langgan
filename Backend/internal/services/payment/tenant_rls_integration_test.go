package payment_test

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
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

// Policies below customers check only their direct parent and rely on the
// parent's policy (migration 83). This follows the whole chain for a second
// business: its rows stay hidden, and a tenant cannot link its own rows to
// them.
func TestTenantRLSFollowsOwnershipChain(t *testing.T) {
	db := paymentTestDB(t)
	const own, other = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other Business');
 INSERT INTO services(id,business_id,name) VALUES ('` + other + `','262acc66-6817-5440-bee6-6a5fbe4a2aba','Other');
 INSERT INTO products(id,service_id,name) VALUES ('` + other + `','` + other + `','Other');
 INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES ('` + other + `','` + other + `','Other',90000,'monthly');
 INSERT INTO customers(id,business_id,name,email) VALUES ('` + other + `','262acc66-6817-5440-bee6-6a5fbe4a2aba','Other','other@example.com');
 INSERT INTO subscriptions(id,customer_id,plan_id,status,start_date) VALUES ('` + other + `','` + other + `','` + other + `','active',NOW());
 INSERT INTO invoices(id,subscription_id,invoice_number,amount,status) VALUES ('` + other + `','` + other + `','INV-OTHER',90000,'pending');
 INSERT INTO invoice_items(invoice_id,item_type,description,unit_price,subtotal) VALUES ('` + other + `','plan','Other',90000,90000),('` + own + `','plan','Own',150000,150000);
 INSERT INTO payments(id,invoice_id,provider,provider_transaction_id,amount,status) VALUES ('` + other + `','` + other + `','xendit','other',90000,'pending'),('` + own + `','` + own + `','xendit','own',150000,'pending');
 INSERT INTO checkout_sessions(id,business_id,invoice_id,payment_id,public_token_hash,reference_id,provider,status,expires_at) VALUES
 ('` + other + `','262acc66-6817-5440-bee6-6a5fbe4a2aba','` + other + `','` + other + `',repeat('a',64),'other','xendit','active',NOW()+interval '1 day'),
 ('` + own + `','b4e3c702-c7fa-595f-a950-3a764254372b','` + own + `','` + own + `',repeat('b',64),'own','xendit','active',NOW()+interval '1 day')`); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	open := func(role, scope string) *sqlx.DB {
		scoped, err := sqlx.Connect("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=%s -c app.business_id=%s'",
			cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, role, scope))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { scoped.Close() })
		return scoped
	}
	tables := []string{"plans", "subscriptions", "invoices", "invoice_items", "payments", "checkout_sessions"}
	tenant := open("paylanggan_tenant", "b4e3c702-c7fa-595f-a950-3a764254372b")
	unscoped := open("paylanggan_tenant", "")
	for _, table := range tables {
		var mine, none, total int
		if err := tenant.Get(&mine, `SELECT count(*) FROM `+table); err != nil || mine != 1 {
			t.Fatalf("tenant saw %d rows in %s: %v", mine, table, err)
		}
		if err := unscoped.Get(&none, `SELECT count(*) FROM `+table); err != nil || none != 0 {
			t.Fatalf("a connection without a business saw %d rows in %s: %v", none, table, err)
		}
		if err := db.Get(&total, `SELECT count(*) FROM `+table); err != nil || total != 2 {
			t.Fatalf("fixture has %d rows in %s: %v", total, table, err)
		}
	}
	for name, query := range map[string]string{
		"subscription on another business's plan":      `UPDATE subscriptions SET plan_id='` + other + `' WHERE id='` + own + `'`,
		"subscription for another business's customer": `INSERT INTO subscriptions(customer_id,plan_id,status,start_date) VALUES ('` + other + `','` + own + `','active',NOW())`,
		"plan on another business's product":           `INSERT INTO plans(product_id,name,price,billing_cycle) VALUES ('` + other + `','X',1,'monthly')`,
		"invoice on another business's subscription":   `INSERT INTO invoices(subscription_id,invoice_number,amount,status) VALUES ('` + other + `','INV-X',1,'pending')`,
		"item on another business's invoice":           `INSERT INTO invoice_items(invoice_id,item_type,description,unit_price,subtotal) VALUES ('` + other + `','plan','X',1,1)`,
		"payment on another business's invoice":        `INSERT INTO payments(invoice_id,provider,provider_transaction_id,amount,status) VALUES ('` + other + `','xendit','x',1,'pending')`,
		"checkout with another business's payment":     `UPDATE checkout_sessions SET payment_id='` + other + `' WHERE id='` + own + `'`,
	} {
		_, err := tenant.Exec(query)
		var pqErr *pq.Error
		if !errors.As(err, &pqErr) || pqErr.Code != "42501" {
			t.Errorf("%s: want a row-level security error, got %v", name, err)
		}
	}
	for _, table := range tables {
		for _, query := range []string{`UPDATE ` + table + ` SET id=id WHERE id<>$1`, `DELETE FROM ` + table + ` WHERE id<>$1`} {
			if table == "invoice_items" {
				query = strings.Replace(query, "id<>$1", "invoice_id<>$1", 1)
			}
			result, err := tenant.Exec(query, own)
			if err != nil {
				// No DELETE grant on some tables is fine as well.
				var pqErr *pq.Error
				if errors.As(err, &pqErr) && pqErr.Code == "42501" {
					continue
				}
				t.Fatal(query, err)
			}
			if n, _ := result.RowsAffected(); n != 0 {
				t.Errorf("%s changed %d rows of another business", query, n)
			}
		}
	}
}
