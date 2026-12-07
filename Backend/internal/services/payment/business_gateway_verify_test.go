package payment_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	paymentsvc "pay-langgan/internal/services/payment"
)

// The credential check looks up a session or order that cannot exist: "not
// found" proves the key works, 401 proves it does not, and anything else
// leaves the gateway unverified.
func TestProviderCredentialVerifier(t *testing.T) {
	cases := []struct {
		name   string
		input  paymentsvc.BusinessGatewayInput
		status int
		body   string
		want   paymentsvc.CredentialCheck
	}{
		{"xendit valid", xenditInput(), 404, `{"error_code":"DATA_NOT_FOUND","message":"not found"}`, paymentsvc.CredentialsVerified},
		{"xendit invalid", xenditInput(), 401, `{"error_code":"INVALID_API_KEY","message":"invalid"}`, paymentsvc.CredentialsRejected},
		{"xendit outage", xenditInput(), 503, `{}`, paymentsvc.CredentialsUnchecked},
		{"xendit validation error", xenditInput(), 400, `{"error_code":"API_VALIDATION_ERROR","message":"invalid session id"}`, paymentsvc.CredentialsUnchecked},
		{"midtrans valid", midtransInput("sandbox"), 200, `{"status_code":"404","status_message":"Transaction doesn't exist."}`, paymentsvc.CredentialsVerified},
		{"midtrans invalid", midtransInput("production"), 401, `{"status_code":"401","status_message":"Unknown Merchant server_key/id"}`, paymentsvc.CredentialsRejected},
		{"midtrans outage", midtransInput("sandbox"), 500, `{"status_code":"500"}`, paymentsvc.CredentialsUnchecked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				key, _, _ := r.BasicAuth()
				probe := strings.TrimSuffix(r.URL.Path[strings.LastIndex(strings.TrimSuffix(r.URL.Path, "/status"), "/")+1:], "/status")
				wantProbe := regexp.MustCompile(`^paylanggan_verify_[0-9a-f]{24}$`)
				if tc.input.Provider == "xendit" {
					wantProbe = regexp.MustCompile(`^ps-[0-9a-f]{24}$`)
				}
				if r.Method != http.MethodGet || !wantProbe.MatchString(probe) || (key != "xnd_development_key" && key != "server-key") {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				prefix := "/xendit/sessions/"
				if tc.input.Provider == "midtrans" {
					prefix = "/" + tc.input.Environment + "/v2/"
				}
				if !strings.HasPrefix(r.URL.Path, prefix) {
					t.Errorf("wrong endpoint %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			// Both providers use the default transport; trust the test server.
			original := http.DefaultTransport
			http.DefaultTransport = server.Client().Transport
			defer func() { http.DefaultTransport = original }()
			verify := paymentsvc.ProviderCredentialVerifier(server.URL+"/xendit", server.URL+"/sandbox", server.URL+"/production")
			if got := verify(context.Background(), tc.input); got != tc.want || calls != 1 {
				t.Fatalf("got %v after %d calls, want %v", got, calls, tc.want)
			}
		})
	}
}

func xenditInput() paymentsvc.BusinessGatewayInput {
	return paymentsvc.BusinessGatewayInput{Provider: "xendit", Environment: "sandbox", XenditSecretKey: "xnd_development_key", XenditCallbackToken: "callback"}
}

func midtransInput(environment string) paymentsvc.BusinessGatewayInput {
	return paymentsvc.BusinessGatewayInput{Provider: "midtrans", Environment: environment, MidtransMerchantID: "M1", MidtransClientKey: "client", MidtransServerKey: "server-key"}
}
