// Package publiclink builds the bearer tokens in links sent to customers
// (invoice emails, checkout emails, trial card registration).
//
// The database never stores such a token. A row keeps a random nonce, and
// the token is HMAC(secret, kind, nonce): only a server holding the secret
// can rebuild it, for example to render an email again. Lookups use the
// SHA-256 hash of the token, the same scheme as checkout_sessions.
package publiclink

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
)

// Kinds of link; each derives a different token from the same nonce.
const (
	InvoiceEmail  = "invoice-email"
	CheckoutEmail = "checkout-email"
	TrialCard     = "trial-card"
)

// TrialPrefix starts every trial card token, so checkout routes can tell it
// apart from a checkout session token.
const TrialPrefix = "trial_"

// ErrNoSecret is returned when the signing secret is not configured.
var ErrNoSecret = errors.New("public link secret is not configured")

// NewNonce returns 32 random bytes for a new link.
func NewNonce() ([]byte, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return nonce, nil
}

// Token is the 43-character token for nonce. Trial card tokens are prefixed
// with TrialPrefix.
func Token(secret, kind string, nonce []byte) (string, error) {
	if secret == "" {
		return "", ErrNoSecret
	}
	if len(nonce) != 32 {
		return "", errors.New("public link nonce must be 32 bytes")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("paylanggan-public-link-v1:" + kind + ":"))
	mac.Write(nonce)
	token := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if kind == TrialCard {
		token = TrialPrefix + token
	}
	return token, nil
}

// Resolve returns the token of a row: rebuilt from its nonce, or for rows
// created before nonces existed, the stored legacy token.
func Resolve(secret, kind string, nonce []byte, legacy *string) (string, error) {
	if len(nonce) > 0 {
		return Token(secret, kind, nonce)
	}
	if legacy != nil && *legacy != "" {
		return *legacy, nil
	}
	return "", errors.New("public link has neither a nonce nor a legacy token")
}

// Hash is the stored lookup form of a token (hex SHA-256), as in
// checkout_sessions.public_token_hash.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// PreviewLink stands in for a customer's invoice link in stored email
// history and dashboard previews.
const PreviewLink = "https://paylanggan.example/invoice-contoh"

// invoiceLink matches a live invoice email link with its token, including
// the download and checkout sub-paths. MaskSQL is the same pattern for
// PostgreSQL regexp_replace.
var invoiceLink = regexp.MustCompile(`https?://[^"'<>\s]*/api/v1/invoice-emails/[A-Za-z0-9_-]{43}(/[A-Za-z0-9_-]+)?`)

// MaskSQL is invoiceLink for PostgreSQL (ARE syntax).
const MaskSQL = `https?://[^"'<>[:space:]]*/api/v1/invoice-emails/[A-Za-z0-9_-]{43}(/[A-Za-z0-9_-]+)?`

// Mask replaces every live invoice link in rendered email HTML with
// PreviewLink, so stored history and previews hold no bearer token.
func Mask(html string) string {
	return invoiceLink.ReplaceAllString(html, PreviewLink)
}
