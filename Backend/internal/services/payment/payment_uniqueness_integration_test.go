package payment_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentservice "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. Migration 63: the database refuses a second
// row for one provider transaction and a second pending payment for one
// invoice, and the application paths that write payments respect both.
func TestPaymentUniquenessPostgres(t *testing.T) {
	const (
		business = "b4e3c702-c7fa-595f-a950-3a764254372b"
		invoice  = "00000000-0000-4000-8000-000000000001"
		other    = "00000000-0000-4000-8000-000000000002"
	)
	db := paymentTestDB(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	exec(`INSERT INTO invoices(id,subscription_id,invoice_number,amount,status) VALUES ($1,'00000000-0000-4000-8000-000000000001','INV-TEST-2',150000,'pending')`, other)
	insert := func(invoiceID, providerName string, transactionID any, status string) error {
		_, err := db.Exec(`INSERT INTO payments(invoice_id,provider,provider_transaction_id,amount,status) VALUES ($1,$2,$3,150000,$4)`,
			invoiceID, providerName, transactionID, status)
		return err
	}
	rejected := func(err error, want string) {
		t.Helper()
		if err == nil {
			t.Fatalf("duplicate accepted, want %s", want)
		}
		mapped := paymentrepo.PaymentWriteError("test insert", err)
		if !errors.Is(mapped, utils.ErrConflict) || !strings.Contains(mapped.Error(), want) {
			t.Fatalf("duplicate not reported as conflict %q: %v", want, mapped)
		}
	}

	t.Run("database", func(t *testing.T) {
		if err := insert(invoice, "xendit", nil, "pending"); err != nil {
			t.Fatal(err)
		}
		rejected(insert(invoice, "midtrans", nil, "pending"), "masih punya pembayaran yang sedang diproses")
		for _, status := range []string{"failed", "expired", "success"} {
			if err := insert(invoice, "xendit", nil, status); err != nil {
				t.Fatalf("closed %s payment next to a pending one: %v", status, err)
			}
		}
		if err := insert(other, "xendit", nil, "pending"); err != nil {
			t.Fatal("pending payment for another invoice:", err)
		}

		if err := insert(invoice, "xendit", "py-same", "success"); err != nil {
			t.Fatal(err)
		}
		rejected(insert(other, "xendit", "py-same", "success"), "already recorded on another payment")
		rejected(insert(invoice, "xendit", "py-same", "failed"), "already recorded on another payment")
		if err := insert(other, "midtrans", "py-same", "success"); err != nil {
			t.Fatal("same id at another provider:", err)
		}
		for i := 0; i < 2; i++ {
			if err := insert(other, "manual", nil, "success"); err != nil {
				t.Fatal("manual payments have no transaction id:", err)
			}
		}
		exec(`DELETE FROM payments`)
	})

	t.Run("checkout refuses an unreconciled pending payment", func(t *testing.T) {
		xendit, err := provider.NewXenditProvider("", "unused", "https://api.xendit.co", true)
		if err != nil {
			t.Fatal(err)
		}
		checkouts, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		checkouts.SetPublicLinkSecret("test-only-public-link-secret")
		if err = insert(invoice, "xendit", nil, "pending"); err != nil {
			t.Fatal(err)
		}
		if _, err = checkouts.CreateLink(ctx, invoice, business); !errors.Is(err, utils.ErrConflict) || !strings.Contains(err.Error(), "masih dicocokkan") {
			t.Fatalf("checkout created next to a pending payment: %v", err)
		}
		exec(`UPDATE payments SET status='expired' WHERE invoice_id=$1`, invoice)
		if _, err = checkouts.CreateLink(ctx, invoice, business); err != nil {
			t.Fatal("checkout after the pending payment closed:", err)
		}
		exec(`DELETE FROM checkout_sessions`)
		exec(`DELETE FROM payments`)
	})

	// A settled Snap checkout that never activated records the Midtrans
	// transaction once: reused when it already belongs to this invoice, refused
	// when it belongs to another.
	for _, owner := range []string{"other-invoice", "same-invoice"} {
		t.Run("midtrans transaction on "+owner, func(t *testing.T) {
			exec(`DELETE FROM checkout_sessions`)
			exec(`DELETE FROM payments`)
			exec(`DELETE FROM webhook_events`)
			exec(`UPDATE invoices SET status='pending',paid_at=NULL WHERE id=$1`, invoice)
			xendit, err := provider.NewXenditProvider("", "unused", "https://api.xendit.co", true)
			if err != nil {
				t.Fatal(err)
			}
			service, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			service.SetPublicLinkSecret("test-only-public-link-secret")
			service.SetBusinessGatewayResolver(midtransTestResolver{&paymentservice.BusinessGatewayRuntime{BusinessID: business, Config: paymentservice.BusinessGatewayInput{
				Provider: "midtrans", Environment: "sandbox", MidtransMerchantID: "merchant-test", MidtransServerKey: "server-test"}}})
			var reference string
			midtrans := &snapStatusServer{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				midtrans.mu.Lock()
				defer midtrans.mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(midtrans.status)
				_, _ = w.Write([]byte(midtrans.body))
			}))
			defer server.Close()
			service.SetMidtransCardProviderFactory(func(g *paymentservice.BusinessGatewayRuntime) paymentservice.MidtransCardProvider {
				return provider.NewMidtransProvider(g.Config.MidtransServerKey, "", server.URL, false)
			})
			if _, err = service.CreateLink(ctx, invoice, business); err != nil {
				t.Fatal(err)
			}
			var checkoutID string
			if err = db.QueryRow(`UPDATE checkout_sessions SET provider='midtrans',checkout_mode='SNAP',status='active',
 provider_session_id='snap-token',expires_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 hour' WHERE invoice_id=$1 RETURNING id,reference_id`, invoice).Scan(&checkoutID, &reference); err != nil {
				t.Fatal(err)
			}
			midtrans.set(http.StatusOK, `{"status_code":"200","transaction_id":"snap-transaction","order_id":"`+reference+`","gross_amount":"150000.00",`+
				`"currency":"IDR","payment_type":"bank_transfer","transaction_status":"settlement","merchant_id":"merchant-test"}`)
			state := func() (checkout, inv string) {
				t.Helper()
				if err := db.QueryRow(`SELECT cs.status,i.status FROM checkout_sessions cs JOIN invoices i ON i.id=cs.invoice_id WHERE cs.id=$1`, checkoutID).Scan(&checkout, &inv); err != nil {
					t.Fatal(err)
				}
				return checkout, inv
			}

			if owner == "other-invoice" {
				if err = insert(other, "midtrans", "snap-transaction", "success"); err != nil {
					t.Fatal(err)
				}
				if err = service.RecoverCheckout(ctx, checkoutID, ""); !errors.Is(err, utils.ErrConflict) || !strings.Contains(err.Error(), "another invoice") {
					t.Fatalf("transaction of another invoice: %v", err)
				}
				if checkout, inv := state(); checkout != "active" || inv != "pending" {
					t.Fatalf("checkout changed: %s %s", checkout, inv)
				}
				var count int
				if err = db.Get(&count, `SELECT COUNT(*) FROM payments WHERE invoice_id=$1`, invoice); err != nil || count != 0 {
					t.Fatalf("payment written for this invoice: %d %v", count, err)
				}
				return
			}
			// Recorded earlier for this invoice, for example by a notification
			// applied before an earlier checkout expired.
			if err = insert(invoice, "midtrans", "snap-transaction", "failed"); err != nil {
				t.Fatal(err)
			}
			if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
				t.Fatal(err)
			}
			if checkout, inv := state(); checkout != "completed" || inv != "paid" {
				t.Fatalf("settlement not applied: %s %s", checkout, inv)
			}
			var rows []struct {
				ID     string `db:"id"`
				Status string `db:"status"`
			}
			if err = db.Select(&rows, `SELECT id,status FROM payments WHERE provider_transaction_id='snap-transaction'`); err != nil || len(rows) != 1 || rows[0].Status != "success" {
				t.Fatalf("payment rows: %+v %v", rows, err)
			}
			var linked string
			if err = db.Get(&linked, `SELECT payment_id FROM checkout_sessions WHERE id=$1`, checkoutID); err != nil || linked != rows[0].ID {
				t.Fatalf("checkout not linked to the recorded payment: %s %v", linked, err)
			}
		})
	}
}
