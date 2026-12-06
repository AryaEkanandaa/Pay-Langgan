package config

import "pay-langgan/internal/secretvault"

// SecretVault builds the vault that seals payment gateway credentials and
// TOTP secrets from PAYMENT_CREDENTIAL_ENCRYPTION_KEY, its version and the
// previous keys.
func (c *Config) SecretVault() (*secretvault.Vault, error) {
	return secretvault.New(c.PaymentCredentialEncryptionKey, c.PaymentCredentialKeyVersion, c.PaymentCredentialPreviousKeys)
}

// SecretVaultOrNil returns nil when the keys are missing or invalid; Validate
// reports why (and stops production).
func (c *Config) SecretVaultOrNil() *secretvault.Vault {
	vault, err := c.SecretVault()
	if err != nil {
		return nil
	}
	return vault
}

// SuperAdminTOTPRequired reports whether a Super Admin must have an
// authenticator enrolled to sign in. Anything but "optional" requires it.
func (c *Config) SuperAdminTOTPRequired() bool {
	return c.SuperAdminTOTP != "optional"
}
