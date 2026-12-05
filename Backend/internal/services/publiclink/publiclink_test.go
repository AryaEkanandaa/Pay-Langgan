package publiclink

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestTokenIsDeterministicPerKindAndNonce(t *testing.T) {
	nonce := bytes.Repeat([]byte{7}, 32)
	a, err := Token("secret", InvoiceEmail, nonce)
	if err != nil || len(a) != 43 {
		t.Fatalf("token %q %v", a, err)
	}
	if b, _ := Token("secret", InvoiceEmail, nonce); b != a {
		t.Fatal("same nonce gave another token")
	}
	for _, other := range []func() (string, error){
		func() (string, error) { return Token("secret", CheckoutEmail, nonce) },
		func() (string, error) { return Token("other-secret", InvoiceEmail, nonce) },
		func() (string, error) { return Token("secret", InvoiceEmail, bytes.Repeat([]byte{8}, 32)) },
	} {
		if b, _ := other(); b == a {
			t.Fatal("token does not depend on kind, secret and nonce")
		}
	}
	trial, err := Token("secret", TrialCard, nonce)
	if err != nil || len(trial) != 49 || !strings.HasPrefix(trial, TrialPrefix) {
		t.Fatalf("trial token %q %v", trial, err)
	}
	if _, err = Token("", InvoiceEmail, nonce); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("empty secret: %v", err)
	}
	if _, err = Token("secret", InvoiceEmail, nonce[:31]); err == nil {
		t.Fatal("short nonce accepted")
	}
}

func TestResolvePrefersNonceOverLegacy(t *testing.T) {
	legacy := "legacy-token"
	if got, err := Resolve("secret", InvoiceEmail, nil, &legacy); err != nil || got != legacy {
		t.Fatalf("legacy: %q %v", got, err)
	}
	nonce := bytes.Repeat([]byte{1}, 32)
	want, _ := Token("secret", InvoiceEmail, nonce)
	if got, err := Resolve("secret", InvoiceEmail, nonce, &legacy); err != nil || got != want {
		t.Fatalf("nonce: %q %v", got, err)
	}
	if _, err := Resolve("secret", InvoiceEmail, nil, nil); err == nil {
		t.Fatal("row without nonce or token resolved")
	}
}

func TestHashMatchesCheckoutScheme(t *testing.T) {
	// echo -n abc | sha256sum
	if got := Hash("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal(got)
	}
}

func TestMaskRemovesLiveInvoiceLinks(t *testing.T) {
	token := strings.Repeat("A", 42) + "_"
	html := `<a href="https://api.example.com/api/v1/invoice-emails/` + token + `">Lihat</a>` +
		`<a href='https://api.example.com/api/v1/invoice-emails/` + token + `/download'>PDF</a> ` +
		`https://api.example.com/api/v1/invoice-emails/` + token + `/checkout tail`
	got := Mask(html)
	if strings.Contains(got, token) || strings.Count(got, PreviewLink) != 3 || !strings.Contains(got, "Lihat") || !strings.HasSuffix(got, " tail") {
		t.Fatalf("masked: %s", got)
	}
	if plain := `<p>no link</p>`; Mask(plain) != plain {
		t.Fatal("changed html without links")
	}
}
