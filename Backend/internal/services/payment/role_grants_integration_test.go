package payment_test

import (
	"errors"
	"testing"

	"github.com/lib/pq"
)

// Run with PAYMENT_INTEGRATION=1. Each statement runs as one application
// role (SET LOCAL ROLE) in its own rolled-back transaction, after every
// migration including 65.
func TestApplicationRoleGrants(t *testing.T) {
	db := paymentTestDB(t)
	const biz = "b4e3c702-c7fa-595f-a950-3a764254372b"
	if _, err := db.Exec(`INSERT INTO platform_subscriptions(business_id) VALUES ($1)`, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_invoices(business_id,period_start,period_end,due_date)
 VALUES ($1, NOW() AT TIME ZONE 'UTC', (NOW() AT TIME ZONE 'UTC') + INTERVAL '1 month', NOW() AT TIME ZONE 'UTC')`, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO audit_logs(business_id,action,entity_type,entity_id) VALUES ($1,'create_customer','customer','x')`, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO platform_audit_logs(business_id,action,entity_type) VALUES ($1,'suspend_business','business')`, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO checkout_rate_limits(bucket_key,window_start,requests) VALUES (repeat('a',64), NOW() AT TIME ZONE 'UTC', 1)`); err != nil {
		t.Fatal(err)
	}

	// run executes query as role and returns the number of rows it touched.
	run := func(role, query string, args ...any) (int64, error) {
		tx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec("SET LOCAL ROLE " + pq.QuoteIdentifier(role)); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(`SELECT set_config('app.business_id',$1,true)`, biz); err != nil {
			t.Fatal(err)
		}
		result, err := tx.Exec(query, args...)
		if err != nil {
			return 0, err
		}
		return result.RowsAffected()
	}
	denied := func(role, query string, args ...any) {
		t.Helper()
		_, err := run(role, query, args...)
		var pg *pq.Error
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: %s: want permission denied, got %v", role, query, err)
		}
	}
	allowed := func(role, query string, wantRows int64, args ...any) {
		t.Helper()
		rows, err := run(role, query, args...)
		if err != nil || (wantRows >= 0 && rows != wantRows) {
			t.Errorf("%s: %s: rows=%d err=%v", role, query, rows, err)
		}
	}
	const tenant, worker, platform, identity = "paylanggan_tenant", "paylanggan_worker", "paylanggan_platform", "paylanggan_identity"

	// Tenant: PayLanggan's own billing is read-only.
	allowed(tenant, `SELECT status FROM platform_invoices`, 1)
	allowed(tenant, `SELECT status FROM platform_subscriptions`, 1)
	denied(tenant, `UPDATE platform_invoices SET status='paid', paid_at=NOW()`)
	denied(tenant, `UPDATE platform_subscriptions SET status='active'`)
	denied(tenant, `INSERT INTO platform_subscriptions(business_id) VALUES ($1)`, biz)
	denied(tenant, `DELETE FROM platform_invoices`)
	denied(tenant, `UPDATE platform_checkout_sessions SET status='completed'`)
	denied(tenant, `DELETE FROM platform_autopay_charges`)
	denied(tenant, `SELECT 1 FROM platform_invoices FOR UPDATE`)

	// Tenant: the activity log is append-only.
	allowed(tenant, `INSERT INTO audit_logs(business_id,action,entity_type) VALUES ($1,'update_business','business')`, 1, biz)
	allowed(tenant, `SELECT id FROM audit_logs`, 1)
	denied(tenant, `UPDATE audit_logs SET action='x'`)
	denied(tenant, `DELETE FROM audit_logs`)
	denied(tenant, `SELECT 1 FROM platform_audit_logs`)

	// Tenant: name and settings only.
	allowed(tenant, `UPDATE businesses SET name='Ganti', meta='{}'::jsonb, updated_at=NOW() AT TIME ZONE 'UTC' WHERE id=$1`, 1, biz)
	allowed(tenant, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, 1, biz)
	denied(tenant, `UPDATE businesses SET status='active'`)
	denied(tenant, `UPDATE businesses SET suspended_at=NULL, suspended_reason=NULL`)
	denied(tenant, `UPDATE businesses SET deleted=TRUE`)
	denied(tenant, `INSERT INTO businesses(name) VALUES ('Baru')`)
	denied(tenant, `DELETE FROM businesses`)

	// Worker: appends to both logs, edits and deletes neither.
	allowed(worker, `INSERT INTO audit_logs(business_id,action,entity_type) VALUES ($1,'renew_subscription','subscription')`, 1, biz)
	allowed(worker, `INSERT INTO platform_audit_logs(business_id,action,entity_type) VALUES ($1,'platform_payment','platform_invoice')`, 1, biz)
	denied(worker, `DELETE FROM audit_logs`)
	denied(worker, `UPDATE platform_audit_logs SET action='x'`)
	denied(worker, `DELETE FROM platform_audit_logs`)
	// It still runs PayLanggan billing, now including a business's checkout.
	allowed(worker, `UPDATE platform_invoices SET status='paid', paid_at=NOW() AT TIME ZONE 'UTC' WHERE business_id=$1`, 1, biz)
	allowed(worker, `INSERT INTO platform_checkout_sessions(invoice_id,reference_id,status)
 SELECT id, 'platform_test_ref', 'creating' FROM platform_invoices WHERE business_id=$1`, 1, biz)

	// Platform console: listed customer and audit columns, nothing else.
	allowed(platform, `SELECT id, business_id, name, email, contact, meta, created_at FROM customers`, -1)
	allowed(platform, `SELECT COUNT(*) FROM customers`, -1)
	denied(platform, `SELECT reminder_opt_out_at FROM customers`)
	denied(platform, `SELECT * FROM customers`)
	allowed(platform, `SELECT id, business_id, user_id, action, entity_type, entity_id, old_value, new_value, created_at FROM audit_logs`, -1)
	denied(platform, `UPDATE audit_logs SET action='x'`)

	// Rate limit buckets: tenant and identity count, only the worker cleans up.
	allowed(tenant, `UPDATE checkout_rate_limits SET requests=requests+1`, 1)
	allowed(identity, `UPDATE checkout_rate_limits SET requests=requests+1`, 1)
	denied(tenant, `DELETE FROM checkout_rate_limits`)
	denied(identity, `DELETE FROM checkout_rate_limits`)
	allowed(worker, `DELETE FROM checkout_rate_limits`, 1)
	denied(platform, `SELECT 1 FROM checkout_rate_limits`)
	denied("paylanggan_resolver", `SELECT 1 FROM checkout_rate_limits`)

	// Resolver: public links are routed by token hash only (migration 66).
	for _, table := range []string{"invoice_email_deliveries", "checkout_email_deliveries", "trial_card_sessions"} {
		allowed("paylanggan_resolver", `SELECT business_id FROM `+table+` WHERE public_token_hash=repeat('a',64)`, -1)
		denied("paylanggan_resolver", `SELECT public_token FROM `+table)
		denied("paylanggan_resolver", `SELECT token_nonce FROM `+table)
	}
}
