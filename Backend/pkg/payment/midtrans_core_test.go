package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMidtransCoreCardRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, password, ok := r.BasicAuth()
		if !ok || key != "tenant-key" || password != "" {
			t.Error("wrong tenant credentials")
		}
		if r.Method == http.MethodPost {
			if r.URL.Path != "/v2/charge" {
				t.Error("wrong charge endpoint")
			}
			var request struct {
				PaymentType string `json:"payment_type"`
				Transaction struct {
					Order  string `json:"order_id"`
					Amount int64  `json:"gross_amount"`
				} `json:"transaction_details"`
				Card map[string]any `json:"credit_card"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatal(err)
			}
			if request.PaymentType != "credit_card" || request.Transaction.Order != "invoice_1_abc" || request.Transaction.Amount != 100000 ||
				request.Card["token_id"] != "card-token" || request.Card["authentication"] != true || len(request.Card) != 2 {
				t.Errorf("incorrect token-based charge: %+v", request)
			}
		} else if r.Method != http.MethodGet || r.URL.Path != "/v2/invoice_1_abc/status" {
			t.Error("wrong status endpoint")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":"201","transaction_id":"transaction-1","order_id":"invoice_1_abc","gross_amount":"100000.00","currency":"IDR","payment_type":"credit_card","transaction_status":"pending","merchant_id":"merchant-1","redirect_url":"https://api.sandbox.midtrans.com/v2/token/authentication"}`))
	}))
	defer server.Close()
	client := NewMidtransProvider("tenant-key", "client-key", server.URL, false)
	result, err := client.ChargeCard(context.Background(), MidtransCardRequest{OrderID: "invoice_1_abc", Amount: 100000, TokenID: "card-token"})
	if err != nil || result.TransactionID != "transaction-1" {
		t.Fatalf("charge failed: %v", err)
	}
	if _, err = client.GetCardTransaction(context.Background(), "invoice_1_abc"); err != nil {
		t.Fatal(err)
	}
}

func TestMidtransAuthenticationURL(t *testing.T) {
	if !ValidMidtransAuthenticationURL("https://card.midtrans.com/v2/token/authentication") {
		t.Error("current Midtrans 3DS domain rejected")
	}
	for _, value := range []string{"http://api.midtrans.com/path", "https://api.midtrans.com.evil.invalid/path", "https://evil.invalid/path", "https://user@api.midtrans.com/path", "https://api.midtrans.com:8443/path"} {
		if ValidMidtransAuthenticationURL(value) {
			t.Errorf("unsafe URL accepted: %s", value)
		}
	}
	if !ValidMidtransAuthenticationURL("https://api.sandbox.veritrans.co.id/v2/token/authentication") {
		t.Error("valid authentication URL rejected")
	}
}

// Midtrans answers an unknown order with status_code 404, either in a 200
// response or as the HTTP status. Recovery relies on telling it apart.
func TestMidtransCoreTransactionNotFound(t *testing.T) {
	for _, httpStatus := range []int{http.StatusOK, http.StatusNotFound} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/v2/invoice_1_snap/status" {
				t.Error("wrong status endpoint")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(httpStatus)
			_, _ = w.Write([]byte(`{"status_code":"404","status_message":"Transaction doesn't exist."}`))
		}))
		client := NewMidtransProvider("tenant-key", "client-key", server.URL, false)
		_, err := client.GetCardTransaction(context.Background(), "invoice_1_snap")
		server.Close()
		var apiErr *MidtransAPIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
			t.Fatalf("HTTP %d: unknown order not reported as 404: %v", httpStatus, err)
		}
	}
}

func TestMidtransCoreExpiredTransaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":"407","transaction_id":"transaction-1","order_id":"invoice_1_snap","gross_amount":"100000.00","payment_type":"bank_transfer","transaction_status":"expire"}`))
	}))
	defer server.Close()
	client := NewMidtransProvider("tenant-key", "client-key", server.URL, false)
	result, err := client.GetCardTransaction(context.Background(), "invoice_1_snap")
	if err != nil || result.TransactionStatus != "expire" || result.StatusCode != "407" {
		t.Fatalf("expired transaction status: %+v %v", result, err)
	}
}

func TestMidtransAuthorizeSaveTokenAndCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/charge":
			var request struct {
				Card map[string]any `json:"credit_card"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatal(err)
			}
			if request.Card["type"] != "authorize" || request.Card["save_token_id"] != true || request.Card["authentication"] != true {
				t.Errorf("not an authorization with a saved token: %+v", request.Card)
			}
			_, _ = w.Write([]byte(`{"status_code":"200","transaction_id":"t-1","order_id":"trial_auth_abc","gross_amount":"10000.00","currency":"IDR","payment_type":"credit_card","transaction_status":"authorize","channel_response_code":"00","saved_token_id":"481111abcdefghijkl1114"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v2/trial_auth_abc/cancel":
			_, _ = w.Write([]byte(`{"status_code":"200","transaction_id":"t-1","order_id":"trial_auth_abc","gross_amount":"10000.00","payment_type":"credit_card","transaction_status":"cancel"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v2/trial_auth_bni/cancel":
			w.WriteHeader(http.StatusPreconditionFailed)
			_, _ = w.Write([]byte(`{"status_code":"412","status_message":"Merchant cannot modify the status of the transaction"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	client := NewMidtransProvider("tenant-key", "client-key", server.URL, false)
	result, err := client.ChargeCard(context.Background(), MidtransCardRequest{OrderID: "trial_auth_abc", Amount: 10000, TokenID: "card-token", Authorize: true, SaveToken: true})
	if err != nil || result.TransactionStatus != "authorize" || result.SavedTokenID != "481111abcdefghijkl1114" || result.ChannelResponseCode != "00" {
		t.Fatalf("authorize: %+v %v", result, err)
	}
	cancelled, err := client.CancelTransaction(context.Background(), "trial_auth_abc")
	if err != nil || cancelled.TransactionStatus != "cancel" {
		t.Fatalf("cancel: %+v %v", cancelled, err)
	}
	var apiErr *MidtransAPIError
	if _, err = client.CancelTransaction(context.Background(), "trial_auth_bni"); !errors.As(err, &apiErr) || apiErr.StatusCode != 412 {
		t.Fatalf("412 not reported: %v", err)
	}
	if _, err = client.CancelTransaction(context.Background(), "a/b"); err == nil {
		t.Fatal("unsafe order ID accepted")
	}
}
