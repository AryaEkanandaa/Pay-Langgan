package payment_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentservice "pay-langgan/internal/services/payment"
	provider "pay-langgan/pkg/payment"
)

// snapStatusServer is the Midtrans Core API status endpoint for one order.
type snapStatusServer struct {
	mu     sync.Mutex
	body   string
	status int
	calls  int
}

func (s *snapStatusServer) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

// Run with PAYMENT_INTEGRATION=1. A Snap checkout whose notification never
// arrived is settled from the authenticated Core API status, and expires only
// after its own expiry when Midtrans has no payment for it.
func TestMidtransSnapRecoveryPostgres(t *testing.T) {
	const (
		invoice  = "00000000-0000-4000-8000-000000000001"
		business = "b4e3c702-c7fa-595f-a950-3a764254372b"
	)
	transaction := func(status, code string) string {
		return `{"status_code":"` + code + `","transaction_id":"snap-transaction","order_id":"ORDER","gross_amount":"150000.00",` +
			`"currency":"IDR","payment_type":"bank_transfer","transaction_status":"` + status + `","merchant_id":"merchant-test"}`
	}
	for _, scenario := range []string{"paid", "not-found", "expire", "wrong-amount"} {
		t.Run(scenario, func(t *testing.T) {
			db := paymentTestDB(t)
			xendit, err := provider.NewXenditProvider("", "unused", "https://api.xendit.co", true)
			if err != nil {
				t.Fatal(err)
			}
			service, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			service.SetPublicLinkSecret("test-only-public-link-secret")
			gateway := &paymentservice.BusinessGatewayRuntime{BusinessID: business, Config: paymentservice.BusinessGatewayInput{
				Provider: "midtrans", Environment: "sandbox", MidtransMerchantID: "merchant-test", MidtransServerKey: "server-test"}}
			service.SetBusinessGatewayResolver(midtransTestResolver{gateway})
			midtrans := &snapStatusServer{}
			var reference string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				midtrans.mu.Lock()
				defer midtrans.mu.Unlock()
				midtrans.calls++
				if key, _, ok := r.BasicAuth(); !ok || key != "server-test" || r.Method != http.MethodGet || r.URL.Path != "/v2/"+reference+"/status" {
					t.Errorf("unexpected Midtrans request %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(midtrans.status)
				_, _ = w.Write([]byte(midtrans.body))
			}))
			defer server.Close()
			service.SetMidtransCardProviderFactory(func(g *paymentservice.BusinessGatewayRuntime) paymentservice.MidtransCardProvider {
				return provider.NewMidtransProvider(g.Config.MidtransServerKey, "", server.URL, false)
			})
			ctx := context.Background()
			if _, err = service.CreateLink(ctx, invoice, business); err != nil {
				t.Fatal(err)
			}
			var checkoutID string
			if err = db.Get(&checkoutID, `SELECT id FROM checkout_sessions WHERE invoice_id=$1`, invoice); err != nil {
				t.Fatal(err)
			}
			if err = db.Get(&reference, `UPDATE checkout_sessions SET provider='midtrans',checkout_mode='SNAP',status='active',
 provider_session_id='snap-token',expires_at=(NOW() AT TIME ZONE 'UTC')+INTERVAL '1 hour' WHERE id=$1 RETURNING reference_id`, checkoutID); err != nil {
				t.Fatal(err)
			}
			body := func(status, code string) string {
				return replaceOrder(transaction(status, code), reference)
			}
			state := func() (checkout, inv string) {
				t.Helper()
				if err := db.QueryRow(`SELECT cs.status,i.status FROM checkout_sessions cs JOIN invoices i ON i.id=cs.invoice_id WHERE cs.id=$1`, checkoutID).Scan(&checkout, &inv); err != nil {
					t.Fatal(err)
				}
				return checkout, inv
			}
			expire := func() {
				t.Helper()
				if _, err := db.Exec(`UPDATE checkout_sessions SET expires_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute' WHERE id=$1`, checkoutID); err != nil {
					t.Fatal(err)
				}
			}

			// The payer opened Snap and chose a method, but has not paid yet.
			midtrans.set(http.StatusOK, body("pending", "201"))
			if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
				t.Fatal("pending:", err)
			}
			if checkout, inv := state(); checkout != "active" || inv != "pending" {
				t.Fatalf("pending changed the checkout: %s %s", checkout, inv)
			}

			switch scenario {
			case "paid":
				midtrans.set(http.StatusOK, body("settlement", "200"))
				if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
					t.Fatal("settlement:", err)
				}
				if checkout, inv := state(); checkout != "completed" || inv != "paid" {
					t.Fatalf("settled payment not applied: %s %s", checkout, inv)
				}
				var payments int
				if err = db.Get(&payments, `SELECT COUNT(*) FROM payments WHERE invoice_id=$1 AND status='success' AND provider='midtrans' AND provider_transaction_id='snap-transaction'`, invoice); err != nil || payments != 1 {
					t.Fatalf("payments: %d %v", payments, err)
				}
			case "not-found":
				midtrans.set(http.StatusOK, `{"status_code":"404","status_message":"Transaction doesn't exist."}`)
				if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
					t.Fatal("not found before expiry:", err)
				}
				if checkout, _ := state(); checkout != "active" {
					t.Fatalf("expired while the payer may still pay: %s", checkout)
				}
				expire()
				// RunMaintenance picks it up like any other open checkout.
				if _, err = db.Exec(`UPDATE checkout_sessions SET next_reconcile_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 second',
 updated_at=(NOW() AT TIME ZONE 'UTC')-INTERVAL '1 minute' WHERE id=$1`, checkoutID); err != nil {
					t.Fatal(err)
				}
				result, err := service.RunMaintenance(ctx, 10)
				if err != nil || result.SessionsChecked != 1 || result.Failures != 0 {
					t.Fatalf("maintenance: %+v %v", result, err)
				}
				if checkout, inv := state(); checkout != "expired" || inv != "pending" {
					t.Fatalf("not found after expiry: %s %s", checkout, inv)
				}
			case "expire":
				midtrans.set(http.StatusOK, body("expire", "407"))
				if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
					t.Fatal("expire before expiry:", err)
				}
				if checkout, _ := state(); checkout != "active" {
					t.Fatalf("expired before the checkout's own expiry: %s", checkout)
				}
				expire()
				if err = service.RecoverCheckout(ctx, checkoutID, ""); err != nil {
					t.Fatal("expire after expiry:", err)
				}
				if checkout, inv := state(); checkout != "expired" || inv != "pending" {
					t.Fatalf("expire after expiry: %s %s", checkout, inv)
				}
			case "wrong-amount":
				midtrans.set(http.StatusOK, replaceAmount(body("settlement", "200")))
				if err = service.RecoverCheckout(ctx, checkoutID, ""); err == nil {
					t.Fatal("mismatched amount accepted")
				}
				if checkout, inv := state(); checkout != "active" || inv != "pending" {
					t.Fatalf("mismatched transaction applied: %s %s", checkout, inv)
				}
			}
		})
	}
}

func replaceOrder(body, reference string) string {
	return strings.Replace(body, `"order_id":"ORDER"`, `"order_id":"`+reference+`"`, 1)
}

func replaceAmount(body string) string {
	return strings.Replace(body, `"gross_amount":"150000.00"`, `"gross_amount":"1.00"`, 1)
}
