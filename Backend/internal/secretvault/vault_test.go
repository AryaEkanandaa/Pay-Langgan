package secretvault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

const business = "b4e3c702-c7fa-595f-a950-3a764254372b"

func TestSealOpenBindsPurposeAndSubject(t *testing.T) {
	v, err := New(key(7), 1, "")
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte(`{"server_key":"keep-me-secret"}`)
	sealed, err := v.Seal(PaymentGateway, business, secret)
	if err != nil || bytes.Contains(sealed, []byte("keep-me-secret")) || sealed[0] != magic || sealed[1] != 1 {
		t.Fatalf("sealed: %x %v", sealed, err)
	}
	plain, current, err := v.Open(PaymentGateway, business, sealed)
	if err != nil || !current || !bytes.Equal(plain, secret) {
		t.Fatalf("open: %q %v %v", plain, current, err)
	}
	if _, _, err = v.Open(PaymentGateway, "00000000-0000-4000-8000-000000000001", sealed); err == nil {
		t.Fatal("opened for another business")
	}
	if _, _, err = v.Open(TOTP, business, sealed); err == nil {
		t.Fatal("opened for another purpose")
	}
	relabelled := append([]byte(nil), sealed...)
	relabelled[1] = 2
	other, _ := New(key(7), 2, "1:"+key(7))
	if _, _, err = other.Open(PaymentGateway, business, relabelled); err == nil {
		t.Fatal("opened with a changed key version")
	}
	if _, err = v.Seal(PaymentGateway, "", secret); err == nil {
		t.Fatal("sealed without a subject")
	}
}

func TestRotationKeepsOldValuesReadable(t *testing.T) {
	old, _ := New(key(1), 1, "")
	sealed, err := old.Seal(PaymentGateway, business, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := New(key(2), 2, "1:"+key(1))
	if err != nil {
		t.Fatal(err)
	}
	plain, current, err := rotated.Open(PaymentGateway, business, sealed)
	if err != nil || current || string(plain) != "secret" {
		t.Fatalf("old value: %q %v %v", plain, current, err)
	}
	resealed, _ := rotated.Seal(PaymentGateway, business, plain)
	if _, current, err = rotated.Open(PaymentGateway, business, resealed); err != nil || !current || Describe(resealed) != "v2" {
		t.Fatalf("resealed: %v %v", current, err)
	}
	// Without the old key the old value is lost, never misread.
	newOnly, _ := New(key(2), 2, "")
	if _, _, err = newOnly.Open(PaymentGateway, business, sealed); err == nil {
		t.Fatal("opened without its key")
	}
}

func TestLegacyValuesOpenOnlyAsPaymentCredentials(t *testing.T) {
	raw := bytes.Repeat([]byte{7}, 32)
	block, _ := aes.NewCipher(raw)
	aead, _ := cipher.NewGCM(block)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	legacy := aead.Seal(nonce, nonce, []byte("legacy-secret"), nil)
	v, _ := New(key(7), 1, "")
	plain, current, err := v.Open(PaymentGateway, business, legacy)
	if err != nil || current || string(plain) != "legacy-secret" {
		t.Fatalf("legacy: %q %v %v", plain, current, err)
	}
	if _, _, err = v.Open(TOTP, business, legacy); err == nil {
		t.Fatal("legacy value opened as a TOTP secret")
	}
	rotated, _ := New(key(9), 2, "1:"+key(7))
	if _, current, err = rotated.Open(PaymentGateway, business, legacy); err != nil || current {
		t.Fatalf("legacy after rotation: %v %v", current, err)
	}
}

func TestNewRejectsBadKeys(t *testing.T) {
	for name, build := range map[string]func() (*Vault, error){
		"empty":            func() (*Vault, error) { return New("", 1, "") },
		"short":            func() (*Vault, error) { return New(base64.StdEncoding.EncodeToString([]byte("short")), 1, "") },
		"version 0":        func() (*Vault, error) { return New(key(1), 0, "") },
		"version 256":      func() (*Vault, error) { return New(key(1), 256, "") },
		"bad previous":     func() (*Vault, error) { return New(key(2), 2, key(1)) },
		"duplicate":        func() (*Vault, error) { return New(key(2), 2, "2:"+key(1)) },
		"bad previous key": func() (*Vault, error) { return New(key(2), 2, "1:abc") },
	} {
		if _, err := build(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	var nilVault *Vault
	if _, err := nilVault.Seal(PaymentGateway, business, nil); err != ErrUnavailable {
		t.Fatalf("nil vault: %v", err)
	}
}
