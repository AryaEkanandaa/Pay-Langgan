package totp

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1 secret "12345678901234567890" (8 digits there;
// the last 6 digits are the 6-digit code).
func TestRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := Code(secret, unix/Period); got != want {
			t.Errorf("t=%d: %s, want %s", unix, got, want)
		}
	}
}

func TestVerifyWindow(t *testing.T) {
	secret, err := NewSecret()
	if err != nil || len(secret) != 20 {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	for _, offset := range []int64{-1, 0, 1} {
		code := Code(secret, Step(now)+offset)
		if step, ok := Verify(secret, code[:3]+" "+code[3:], now); !ok || step != Step(now)+offset {
			t.Fatalf("offset %d refused", offset)
		}
	}
	for _, offset := range []int64{-2, 2} {
		if _, ok := Verify(secret, Code(secret, Step(now)+offset), now); ok {
			t.Fatalf("offset %d accepted", offset)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok := Verify(secret, bad, now); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestURI(t *testing.T) {
	uri := URI("PayLanggan", "admin@example.com", []byte("12345678901234567890"))
	if !strings.HasPrefix(uri, "otpauth://totp/PayLanggan:admin@example.com?") || !strings.Contains(uri, "secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ") || !strings.Contains(uri, "issuer=PayLanggan") {
		t.Fatal(uri)
	}
}
