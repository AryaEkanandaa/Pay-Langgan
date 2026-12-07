package payment

import (
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func signMidtrans(event midtransNotification, key string) string {
	sum := sha512.Sum512([]byte(event.OrderID + event.StatusCode + event.GrossAmount + key))
	return hex.EncodeToString(sum[:])
}

// The newer Midtrans dashboard signs notifications with a separate Signature
// Secret Key; older accounts sign with the server key.
func TestMidtransNotificationSigned(t *testing.T) {
	event := midtransNotification{OrderID: "invoice_1", StatusCode: "200", GrossAmount: "105000.00"}
	withSignatureKey := BusinessGatewayInput{MidtransServerKey: "server", MidtransSignatureKey: "signature"}
	serverOnly := BusinessGatewayInput{MidtransServerKey: "server"}
	cases := []struct {
		name   string
		config BusinessGatewayInput
		key    string
		want   bool
	}{
		{"signature secret key", withSignatureKey, "signature", true},
		{"server key while a signature key is set", withSignatureKey, "server", true},
		{"server key on an older account", serverOnly, "server", true},
		{"signature key not configured", serverOnly, "signature", false},
		{"unknown key", withSignatureKey, "other", false},
		{"empty key", BusinessGatewayInput{}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := event
			e.SignatureKey = signMidtrans(e, tc.key)
			if got := midtransNotificationSigned(tc.config, e); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestValidateMidtransSignatureKey(t *testing.T) {
	base := BusinessGatewayInput{Provider: "midtrans", Environment: "sandbox", MidtransMerchantID: "M1", MidtransClientKey: "c", MidtransServerKey: "s"}
	got, err := validateBusinessGateway(BusinessGatewayInput{Provider: base.Provider, Environment: base.Environment, MidtransMerchantID: "M1", MidtransClientKey: "c", MidtransServerKey: "s", MidtransSignatureKey: "  sig  "})
	if err != nil || got.MidtransSignatureKey != "sig" {
		t.Fatalf("signature key not trimmed: %q %v", got.MidtransSignatureKey, err)
	}
	if got, err := validateBusinessGateway(base); err != nil || got.MidtransSignatureKey != "" {
		t.Fatalf("signature key must stay optional: %v", err)
	}
	long := base
	long.MidtransSignatureKey = string(make([]byte, 513))
	if _, err := validateBusinessGateway(long); err == nil {
		t.Fatal("overlong signature key accepted")
	}
	xendit := BusinessGatewayInput{Provider: "xendit", Environment: "sandbox", XenditSecretKey: "k", XenditCallbackToken: "t", MidtransSignatureKey: "sig"}
	if got, err := validateBusinessGateway(xendit); err != nil || got.MidtransSignatureKey != "" {
		t.Fatalf("Xendit gateway kept a Midtrans signature key: %v", err)
	}
}
