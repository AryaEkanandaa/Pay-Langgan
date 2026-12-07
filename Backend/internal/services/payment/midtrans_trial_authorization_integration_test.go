package payment_test

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	billingrepo "pay-langgan/internal/repositories/billing"
	paymentrepo "pay-langgan/internal/repositories/payment"
	payment "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

const (
	trialBusiness    = "b4e3c702-c7fa-595f-a950-3a764254372b"
	trialMerchant    = "M-trial-test"
	trialServerKey   = "SB-Mid-server-trial-test"
	trialSavedToken  = "481111fZWtcHLgPDqTFxQmBeBoVvq1114"
	trialRedirectURL = "https://api.sandbox.midtrans.com/v2/token/rba/redirect/trial"
)

// fakeMidtrans is an httptest Core API: charge, status and cancel.
type fakeMidtrans struct {
	t  *testing.T
	mu sync.Mutex
	// What the next charge answers: authorize, 3ds, other_merchant,
	// channel_failure or network (the request reaches Midtrans, the
	// connection drops before the answer).
	mode         string
	savedToken   string
	cancelFail   int
	cancelStatus int // HTTP/status code of a failed cancel (500 or 412)
	charges      []map[string]any
	cancels      int
	transactions map[string]map[string]any
}

func newFakeMidtrans(t *testing.T) (*fakeMidtrans, *httptest.Server) {
	f := &fakeMidtrans{t: t, mode: "authorize", savedToken: trialSavedToken, cancelStatus: 500, transactions: map[string]map[string]any{}}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	return f, server
}

func (f *fakeMidtrans) serve(w http.ResponseWriter, r *http.Request) {
	user, _, ok := r.BasicAuth()
	if !ok || user != trialServerKey {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status_code":"401"}`))
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	write := func(status int, body map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	path := strings.TrimPrefix(r.URL.Path, "/v2/")
	switch {
	case r.Method == http.MethodPost && path == "charge":
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("charge body: %v", err)
		}
		f.charges = append(f.charges, body)
		// Midtrans answers a refused request with HTTP 200 and the code in the body.
		if f.mode == "no_mid_tid" || f.mode == "declined_402" {
			message := "No MID/TID for this transaction"
			if f.mode == "declined_402" {
				message = "Payment type credit_card is not activated"
			}
			write(200, map[string]any{"status_code": "402", "status_message": message})
			return
		}
		details := body["transaction_details"].(map[string]any)
		order := details["order_id"].(string)
		tx := map[string]any{"status_code": "200", "transaction_id": fmt.Sprintf("tx-%d", len(f.charges)), "order_id": order,
			"gross_amount": fmt.Sprintf("%.2f", details["gross_amount"].(float64)), "currency": "IDR", "payment_type": "credit_card",
			"transaction_status": "authorize", "fraud_status": "accept", "merchant_id": trialMerchant, "channel_response_code": "00"}
		response := map[string]any{}
		for k, v := range tx {
			response[k] = v
		}
		switch f.mode {
		case "3ds":
			tx["status_code"], tx["transaction_status"] = "201", "pending"
			delete(tx, "channel_response_code")
			response = map[string]any{}
			for k, v := range tx {
				response[k] = v
			}
			response["redirect_url"] = trialRedirectURL
		case "other_merchant":
			tx["merchant_id"], response["merchant_id"] = "M-someone-else", "M-someone-else"
		case "channel_failure":
			tx["channel_response_code"], response["channel_response_code"] = "05", "05"
		}
		if f.mode != "3ds" {
			response["saved_token_id"] = f.savedToken
		}
		f.transactions[order] = tx
		if f.mode == "network" {
			panic(http.ErrAbortHandler)
		}
		write(200, response)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/status"):
		tx, ok := f.transactions[strings.TrimSuffix(path, "/status")]
		if !ok {
			write(404, map[string]any{"status_code": "404", "status_message": "Transaction doesn't exist."})
			return
		}
		write(200, tx) // Get Status carries no saved_token_id.
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/cancel"):
		f.cancels++
		tx, ok := f.transactions[strings.TrimSuffix(path, "/cancel")]
		if !ok {
			write(404, map[string]any{"status_code": "404"})
			return
		}
		if f.cancelFail > 0 {
			f.cancelFail--
			write(f.cancelStatus, map[string]any{"status_code": fmt.Sprint(f.cancelStatus), "status_message": "Merchant cannot modify the status of the transaction"})
			return
		}
		tx["transaction_status"], tx["status_code"] = "cancel", "200"
		write(200, tx)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeMidtrans) set(order, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transactions[order]["transaction_status"] = status
	if status == "authorize" {
		f.transactions[order]["status_code"] = "200"
		f.transactions[order]["channel_response_code"] = "00"
	}
}

func (f *fakeMidtrans) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.charges), f.cancels
}

type trialAuthFixture struct {
	db       *database.DB
	checkout *payment.CheckoutService
	fake     *fakeMidtrans
	runtime  *payment.BusinessGatewayRuntime
	token    string
	subID    string
}

func newTrialAuthFixture(t *testing.T) *trialAuthFixture {
	t.Helper()
	db := paymentTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month'); INSERT INTO plans(id,product_id,name,price,billing_cycle,trial_days) VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Trial',100000,'monthly',7)`); err != nil {
		t.Fatal(err)
	}
	fake, server := newFakeMidtrans(t)
	mock, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	checkout, _ := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), mock, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	runtime := &payment.BusinessGatewayRuntime{BusinessID: trialBusiness, Config: payment.BusinessGatewayInput{Provider: "midtrans", Environment: "sandbox",
		MidtransMerchantID: trialMerchant, MidtransClientKey: "SB-Mid-client-trial", MidtransServerKey: trialServerKey}}
	checkout.SetBusinessGatewayResolver(midtransTestResolver{runtime})
	checkout.SetMidtransCardProviderFactory(func(g *payment.BusinessGatewayRuntime) payment.MidtransCardProvider {
		return provider.NewMidtransProvider(g.Config.MidtransServerKey, g.Config.MidtransClientKey, server.URL, false)
	})
	merchant := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	req := payment.MerchantOrderRequest{ExternalOrderID: "trial-auth", PlanID: "00000000-0000-4000-8000-000000000002"}
	req.Customer.Name = "Buyer"
	req.Customer.Email = "buyer@example.invalid"
	req.Customer.Mobile = "+628123456789"
	order, err := merchant.CreateOrder(ctx, trialBusiness, req)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(order.CheckoutURL, "http://localhost:5173/checkout/")
	if _, err = checkout.AuthorizeMidtransTrialCard(ctx, token, payment.MidtransTrialAuthorizationRequest{TokenID: "card-token-1"}); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("authorization before consent: %v", err)
	}
	if _, err = checkout.Start(ctx, token, models.StartCheckoutRequest{CardConsent: true}); err != nil {
		t.Fatal(err)
	}
	return &trialAuthFixture{db: db, checkout: checkout, fake: fake, runtime: runtime, token: token, subID: order.SubscriptionID}
}

func (x *trialAuthFixture) authorize(t *testing.T, cardToken string) (*models.MidtransCardCheckoutResponse, error) {
	t.Helper()
	return x.checkout.AuthorizeMidtransTrialCard(context.Background(), x.token, payment.MidtransTrialAuthorizationRequest{TokenID: cardToken})
}

type trialAuthRow struct {
	OrderID       string  `db:"order_id"`
	Status        string  `db:"status"`
	Failure       *string `db:"failure_reason"`
	SavedToken    *string `db:"saved_token_id"`
	CancelStatus  string  `db:"cancel_status"`
	CancelAttempt int     `db:"cancel_attempts"`
	CancelError   *string `db:"cancel_error"`
}

func (x *trialAuthFixture) rows(t *testing.T) []trialAuthRow {
	t.Helper()
	var rows []trialAuthRow
	if err := x.db.Select(&rows, `SELECT a.order_id,a.status,a.failure_reason,a.saved_token_id,a.cancel_status,a.cancel_attempts,a.cancel_error
 FROM trial_card_authorizations a JOIN trial_card_sessions t ON t.id=a.trial_card_session_id WHERE t.subscription_id=$1 ORDER BY a.created_at,a.id`, x.subID); err != nil {
		t.Fatal(err)
	}
	return rows
}

// state returns the session status, its verification level and the token of
// the enabled autopay method.
func (x *trialAuthFixture) state(t *testing.T) (string, string, string) {
	t.Helper()
	var status, level, token string
	if err := x.db.QueryRow(`SELECT t.status,COALESCE(t.verification_level,''),COALESCE((SELECT pm.token FROM subscription_autopay a JOIN payment_methods pm ON pm.id=a.payment_method_id WHERE a.subscription_id=t.subscription_id AND a.enabled),'')
 FROM trial_card_sessions t WHERE t.subscription_id=$1`, x.subID).Scan(&status, &level, &token); err != nil {
		t.Fatal(err)
	}
	return status, level, token
}

func (x *trialAuthFixture) notify(order, status, statusCode, gross, savedToken, serverKey string) (bool, error) {
	sum := sha512.Sum512([]byte(order + statusCode + gross + serverKey))
	body := map[string]any{"order_id": order, "status_code": statusCode, "gross_amount": gross, "transaction_status": status,
		"transaction_id": "tx-notified", "merchant_id": trialMerchant, "fraud_status": "accept", "payment_type": "credit_card",
		"channel_response_code": "0", "signature_key": hex.EncodeToString(sum[:])}
	if savedToken != "" {
		body["saved_token_id"] = savedToken
	}
	payload, _ := json.Marshal(body)
	return x.checkout.ProcessBusinessGatewayWebhook(context.Background(), "webhook-trial", "", payload)
}

func (x *trialAuthFixture) dueNow(t *testing.T) {
	t.Helper()
	if _, err := x.db.Exec(`UPDATE trial_card_authorizations SET next_cancel_at=NOW()-INTERVAL '1 second' WHERE cancel_status IN ('pending','review')`); err != nil {
		t.Fatal(err)
	}
}

func TestMidtransTrialAuthorizationPostgres(t *testing.T) {
	t.Run("success holds the configured amount, saves the server token and cancels", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.checkout.SetMidtransTrialAuthAmount(15000)
		result, err := x.authorize(t, "card-token-1")
		if err != nil || result.Status != "completed" {
			t.Fatalf("authorize: %+v %v", result, err)
		}
		charge := x.fake.charges[0]
		card := charge["credit_card"].(map[string]any)
		if card["type"] != "authorize" || card["save_token_id"] != true || card["token_id"] != "card-token-1" || card["authentication"] != true ||
			charge["transaction_details"].(map[string]any)["gross_amount"] != float64(15000) {
			t.Fatalf("charge request: %+v", charge)
		}
		status, level, token := x.state(t)
		if status != "completed" || level != "provider_confirmed" || token != trialSavedToken {
			t.Fatalf("trial: %s %s %s", status, level, token)
		}
		rows := x.rows(t)
		if len(rows) != 1 || rows[0].Status != "authorized" || rows[0].CancelStatus != "cancelled" || !strings.HasPrefix(rows[0].OrderID, "trial_auth_") {
			t.Fatalf("authorization: %+v", rows)
		}
		// A browser retry charges nothing.
		if again, err := x.authorize(t, "card-token-2"); err != nil || again.Status != "completed" {
			t.Fatalf("retry: %+v %v", again, err)
		}
		if charges, cancels := x.fake.counts(); charges != 1 || cancels != 1 {
			t.Fatalf("charges=%d cancels=%d", charges, cancels)
		}
		// Token mismatch: a signed notification with another token for the
		// same order is refused and changes nothing.
		if _, err = x.notify(rows[0].OrderID, "authorize", "200", "15000.00", "481111someOtherSavedToken99", trialServerKey); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("mismatched token accepted: %v", err)
		}
		if _, _, token = x.state(t); token != trialSavedToken {
			t.Fatalf("token replaced: %s", token)
		}
	})

	t.Run("3-D Secure: verified by the server, token from the signed notification", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "3ds"
		result, err := x.authorize(t, "card-token-1")
		if err != nil || result.Status != "pending" || result.AuthenticationURL != trialRedirectURL {
			t.Fatalf("authorize: %+v %v", result, err)
		}
		if again, err := x.authorize(t, "card-token-2"); err != nil || again.AuthenticationURL != trialRedirectURL {
			t.Fatalf("retry: %+v %v", again, err)
		}
		if charges, _ := x.fake.counts(); charges != 1 {
			t.Fatalf("retry charged again: %d", charges)
		}
		order := x.rows(t)[0].OrderID
		x.fake.set(order, "authorize")
		public, err := x.checkout.VerifyMidtransTrialCard(context.Background(), x.token)
		if err != nil || public.CheckoutStatus != "active" || public.TrialCardAuthorization != "verifying" {
			t.Fatalf("verify: %+v %v", public, err)
		}
		if row := x.rows(t)[0]; row.Status != "authorized" || row.SavedToken != nil || row.CancelStatus != "cancelled" {
			t.Fatalf("after verify: %+v", row)
		}
		if _, err = x.notify(order, "authorize", "200", "10000.00", trialSavedToken, "wrong-server-key"); !errors.Is(err, utils.ErrUnauthorized) {
			t.Fatalf("unsigned notification accepted: %v", err)
		}
		if _, err = x.notify(order, "authorize", "200", "10000.00", trialSavedToken, trialServerKey); err != nil {
			t.Fatal(err)
		}
		if status, level, token := x.state(t); status != "completed" || level != "provider_confirmed" || token != trialSavedToken {
			t.Fatalf("trial: %s %s %s", status, level, token)
		}
	})

	t.Run("other merchant is refused and released", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "other_merchant"
		if _, err := x.authorize(t, "card-token-1"); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("other merchant accepted: %v", err)
		}
		row := x.rows(t)[0]
		if row.Status != "failed" || row.Failure == nil || *row.Failure != "merchant_mismatch" || row.SavedToken != nil || row.CancelStatus != "cancelled" {
			t.Fatalf("row: %+v", row)
		}
		if status, _, token := x.state(t); status != "active" || token != "" {
			t.Fatalf("trial started: %s %s", status, token)
		}
	})

	t.Run("bank response other than 00 is refused and released", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "channel_failure"
		if _, err := x.authorize(t, "card-token-1"); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("channel failure accepted: %v", err)
		}
		row := x.rows(t)[0]
		if row.Status != "failed" || *row.Failure != "channel_response" || row.CancelStatus != "cancelled" {
			t.Fatalf("row: %+v", row)
		}
		if status, _, _ := x.state(t); status != "active" {
			t.Fatalf("trial started: %s", status)
		}
	})

	t.Run("3-D Secure rejected, then another card", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "3ds"
		if _, err := x.authorize(t, "card-token-1"); err != nil {
			t.Fatal(err)
		}
		x.fake.set(x.rows(t)[0].OrderID, "deny")
		public, err := x.checkout.VerifyMidtransTrialCard(context.Background(), x.token)
		if err != nil || public.CheckoutStatus != "active" || public.TrialCardAuthorization != "failed" {
			t.Fatalf("verify: %+v %v", public, err)
		}
		if row := x.rows(t)[0]; row.Status != "failed" || *row.Failure != "deny" || row.CancelStatus != "not_needed" {
			t.Fatalf("row: %+v", row)
		}
		x.fake.mode = "authorize"
		if result, err := x.authorize(t, "card-token-2"); err != nil || result.Status != "completed" {
			t.Fatalf("second card: %+v %v", result, err)
		}
		if charges, cancels := x.fake.counts(); charges != 2 || cancels != 1 {
			t.Fatalf("charges=%d cancels=%d", charges, cancels)
		}
	})

	t.Run("network error is recovered without a second charge", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "network"
		if _, err := x.authorize(t, "card-token-1"); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("lost response: %v", err)
		}
		if row := x.rows(t)[0]; row.Status != "charging" {
			t.Fatalf("row: %+v", row)
		}
		// Maintenance finds the authorization by order ID (Get Status has no
		// saved token) and releases it.
		if _, err := x.db.Exec(`UPDATE trial_card_authorizations SET updated_at=NOW()-INTERVAL '5 minutes'`); err != nil {
			t.Fatal(err)
		}
		result, err := x.checkout.RunMaintenance(context.Background(), 10)
		if err != nil || result.Failures != 0 {
			t.Fatalf("maintenance: %+v %v", result, err)
		}
		row := x.rows(t)[0]
		if row.Status != "authorized" || row.CancelStatus != "cancelled" {
			t.Fatalf("row: %+v", row)
		}
		x.fake.mode = "authorize"
		if result, err := x.authorize(t, "card-token-2"); err != nil || result.Status != "verifying" {
			t.Fatalf("retry: %+v %v", result, err)
		}
		if charges, _ := x.fake.counts(); charges != 1 {
			t.Fatalf("charged again: %d", charges)
		}
		if _, err = x.notify(row.OrderID, "authorize", "200", "10000.00", trialSavedToken, trialServerKey); err != nil {
			t.Fatal(err)
		}
		if status, _, token := x.state(t); status != "completed" || token != trialSavedToken {
			t.Fatalf("trial: %s %s", status, token)
		}
	})

	t.Run("failed cancel keeps the trial and is retried by maintenance", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.cancelFail = 2
		if result, err := x.authorize(t, "card-token-1"); err != nil || result.Status != "completed" {
			t.Fatalf("authorize: %+v %v", result, err)
		}
		if row := x.rows(t)[0]; row.CancelStatus != "pending" || row.CancelAttempt != 1 || row.CancelError == nil || *row.CancelError != "cancel_rejected_500" {
			t.Fatalf("after first cancel: %+v", row)
		}
		if status, _, _ := x.state(t); status != "completed" {
			t.Fatalf("trial undone: %s", status)
		}
		// Not due yet: nothing is retried.
		if _, err := x.checkout.RunMaintenance(context.Background(), 10); err != nil {
			t.Fatal(err)
		}
		if _, cancels := x.fake.counts(); cancels != 1 {
			t.Fatalf("retried early: %d", cancels)
		}
		x.dueNow(t)
		if result, err := x.checkout.RunMaintenance(context.Background(), 10); err != nil || result.Failures != 1 {
			t.Fatalf("second attempt: %+v %v", result, err)
		}
		x.dueNow(t)
		if result, err := x.checkout.RunMaintenance(context.Background(), 10); err != nil || result.Failures != 0 {
			t.Fatalf("third attempt: %+v %v", result, err)
		}
		if row := x.rows(t)[0]; row.CancelStatus != "cancelled" || row.CancelAttempt != 2 || row.CancelError != nil {
			t.Fatalf("after retry: %+v", row)
		}
		if _, cancels := x.fake.counts(); cancels != 3 {
			t.Fatalf("cancels=%d", cancels)
		}
	})

	t.Run("cancel refused by the bank goes to review", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.cancelFail, x.fake.cancelStatus = 100, 412
		if _, err := x.authorize(t, "card-token-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := x.db.Exec(`UPDATE trial_card_authorizations SET cancel_attempts=7`); err != nil {
			t.Fatal(err)
		}
		x.dueNow(t)
		result, err := x.checkout.RunMaintenance(context.Background(), 10)
		if err != nil || result.Failures != 0 || result.TrialCancelReview != 1 {
			t.Fatalf("maintenance: %+v %v", result, err)
		}
		row := x.rows(t)[0]
		if row.CancelStatus != "review" || *row.CancelError != "cancel_not_allowed" {
			t.Fatalf("row: %+v", row)
		}
		// Once the authorization expires at Midtrans it is released.
		x.fake.set(row.OrderID, "expire")
		x.dueNow(t)
		if result, err = x.checkout.RunMaintenance(context.Background(), 10); err != nil || result.TrialCancelReview != 0 {
			t.Fatalf("maintenance: %+v %v", result, err)
		}
		if row = x.rows(t)[0]; row.CancelStatus != "released" {
			t.Fatalf("row: %+v", row)
		}
	})

	t.Run("no MID/TID falls back to Register Card", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "no_mid_tid"
		ctx := context.Background()
		receipt := payment.MidtransTrialRegistration{SavedTokenID: trialSavedToken, TransactionID: "0f9b4c5e-1a2b-4c3d-8e9f-0a1b2c3d4e5f"}
		// Register Card is closed until the server has seen Midtrans refuse an authorization.
		if _, err := x.checkout.RegisterMidtransTrialCard(ctx, x.token, receipt); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("register before refusal: %v", err)
		}
		result, err := x.authorize(t, "card-token-1")
		if err != nil || result.Status != "register_required" {
			t.Fatalf("authorize: %+v %v", result, err)
		}
		rows := x.rows(t)
		if len(rows) != 1 || rows[0].Status != "failed" || rows[0].Failure == nil || *rows[0].Failure != "authorize_unsupported" {
			t.Fatalf("rows: %+v", rows)
		}
		// A retry does not charge again.
		if result, err = x.authorize(t, "card-token-2"); err != nil || result.Status != "register_required" {
			t.Fatalf("second authorize: %+v %v", result, err)
		}
		if charges, _ := x.fake.counts(); charges != 1 {
			t.Fatalf("charges=%d", charges)
		}
		if _, err = x.checkout.RegisterMidtransTrialCard(ctx, x.token, payment.MidtransTrialRegistration{SavedTokenID: "not a token", TransactionID: receipt.TransactionID}); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("invalid receipt: %v", err)
		}
		if _, err = x.checkout.RegisterMidtransTrialCard(ctx, x.token, receipt); err != nil {
			t.Fatalf("register: %v", err)
		}
		if status, level, token := x.state(t); status != "completed" || level != "registered" || token != trialSavedToken {
			t.Fatalf("state: %s %s %s", status, level, token)
		}
		var sub string
		if err = x.db.Get(&sub, `SELECT status FROM subscriptions WHERE id=$1`, x.subID); err != nil || sub != "trial" {
			t.Fatalf("subscription: %s %v", sub, err)
		}
		// Repeating the receipt is harmless.
		if _, err = x.checkout.RegisterMidtransTrialCard(ctx, x.token, receipt); err != nil {
			t.Fatalf("register again: %v", err)
		}
	})

	t.Run("other 402 refusals do not open Register Card", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "declined_402"
		if _, err := x.authorize(t, "card-token-1"); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("authorize: %v", err)
		}
		if rows := x.rows(t); len(rows) != 1 || rows[0].Failure == nil || *rows[0].Failure != "charge_rejected_402" {
			t.Fatalf("rows: %+v", rows)
		}
		receipt := payment.MidtransTrialRegistration{SavedTokenID: trialSavedToken, TransactionID: "0f9b4c5e-1a2b-4c3d-8e9f-0a1b2c3d4e5f"}
		if _, err := x.checkout.RegisterMidtransTrialCard(context.Background(), x.token, receipt); !errors.Is(err, utils.ErrConflict) {
			t.Fatalf("register: %v", err)
		}
	})

	t.Run("attempts per link are capped", func(t *testing.T) {
		x := newTrialAuthFixture(t)
		x.fake.mode = "channel_failure"
		for i := 0; i < 5; i++ {
			if _, err := x.authorize(t, fmt.Sprintf("card-token-%d", i)); !errors.Is(err, utils.ErrConflict) {
				t.Fatalf("attempt %d: %v", i, err)
			}
		}
		if _, err := x.authorize(t, "card-token-6"); err == nil || !strings.Contains(err.Error(), "terlalu banyak") {
			t.Fatalf("cap: %v", err)
		}
		if charges, _ := x.fake.counts(); charges != 5 {
			t.Fatalf("charges=%d", charges)
		}
	})
}
