package billing

import (
	"strings"
	"testing"

	"pay-langgan/internal/config"
)

func TestUnsubscribeTokenRoundTrip(t *testing.T) {
	id := "6f1c1c8e-6b1a-4b38-9d6e-0b8b8c1f2a10"
	token, ok := UnsubscribeToken("secret", id)
	if !ok {
		t.Fatal("token not built")
	}
	if got, ok := ParseUnsubscribeToken("secret", token); !ok || got != id {
		t.Fatalf("round trip: %q %v", got, ok)
	}
	if _, ok := ParseUnsubscribeToken("other-secret", token); ok {
		t.Fatal("token accepted with another secret")
	}
	tampered := []byte(token)
	tampered[3] ^= 1
	if _, ok := ParseUnsubscribeToken("secret", string(tampered)); ok {
		t.Fatal("tampered token accepted")
	}
	for _, bad := range []string{"", "abc", token + "A"} {
		if _, ok := ParseUnsubscribeToken("secret", bad); ok {
			t.Fatalf("malformed token accepted: %q", bad)
		}
	}
	if _, ok := UnsubscribeToken("secret", "not-a-uuid"); ok {
		t.Fatal("token built for an invalid id")
	}
	url := UnsubscribeURL(&config.Config{JWTSecret: "secret", APIPublicURL: "https://api.example/"}, id)
	if url != "https://api.example/api/v1/email-unsubscribe/"+token || strings.Contains(url, id) {
		t.Fatalf("unsubscribe URL: %s", url)
	}
}
