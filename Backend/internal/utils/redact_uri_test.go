package utils

import (
	"strings"
	"testing"
)

func TestRedactURIHidesTokens(t *testing.T) {
	token := strings.Repeat("A", 43)
	cases := map[string]string{
		"/api/v1/checkout/" + token:                               "/api/v1/checkout/REDACTED",
		"/api/v1/checkout/trial_" + token + "/card-authorization": "/api/v1/checkout/REDACTED/card-authorization",
		"/api/v1/invoice-emails/" + token + "/download":           "/api/v1/invoice-emails/REDACTED/download",
		"/api/v1/email-unsubscribe/short":                         "/api/v1/email-unsubscribe/REDACTED",
		"/api/v1/webhooks/business-gateways/hook-id":              "/api/v1/webhooks/business-gateways/REDACTED",
		// A long generated segment on a route added later.
		"/api/v1/new-route/" + token: "/api/v1/new-route/REDACTED",
		"/somewhere/trial_x":         "/somewhere/REDACTED",
		// Public IDs stay readable.
		"/api/v1/invoices/0c5a3f40-8d3e-4c55-9b67-2f3c4f6c1a90":     "/api/v1/invoices/0c5a3f40-8d3e-4c55-9b67-2f3c4f6c1a90",
		"/api/v1/embed/sites/pl_site_" + token + "/plans/pl_plan_x": "/api/v1/embed/sites/pl_site_" + token + "/plans/pl_plan_x",
		"/api/v1/portal/pl_site_abc/overview":                       "/api/v1/portal/pl_site_abc/overview",
		"/health":                                                   "/health",
		"/":                                                         "/",
	}
	for path, want := range cases {
		if got := RedactURI(path, ""); got != want {
			t.Errorf("RedactURI(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestRedactURIHidesQueryValues(t *testing.T) {
	got := RedactURI("/api/v1/customers", "page=2&search=budi%40example.com&token=secret&coupon_code=SAVE10")
	for _, leaked := range []string{"budi", "secret", "SAVE10"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("query value leaked: %s", got)
		}
	}
	if !strings.Contains(got, "page=2") || !strings.Contains(got, "search=REDACTED") {
		t.Fatalf("query keys or safe values lost: %s", got)
	}
	if got := RedactURI("/x", "%zz"); got != "/x?REDACTED" {
		t.Fatalf("unreadable query: %s", got)
	}
}
