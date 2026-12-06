package payment_test

import (
	"testing"

	"pay-langgan/internal/secretvault"
)

func testVault(t *testing.T) *secretvault.Vault {
	t.Helper()
	vault, err := secretvault.New("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	return vault
}
