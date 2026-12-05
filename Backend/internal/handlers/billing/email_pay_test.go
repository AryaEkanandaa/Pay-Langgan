package billing

import (
	"strings"
	"testing"
)

// The payment link in an email explains why it no longer opens a checkout.
func TestPayLinkClosedMessage(t *testing.T) {
	for status, want := range map[string]string{
		"paid":      "sudah lunas",
		"cancelled": "sudah dibatalkan",
		"failed":    "tidak lagi menunggu pembayaran",
	} {
		if got := payLinkClosedMessage(status); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not mention %q", status, got, want)
		}
	}
}
