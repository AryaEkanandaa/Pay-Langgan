// Package totp implements time-based one-time passwords (RFC 6238) as used by
// authenticator apps: HMAC-SHA1, 6 digits, 30-second steps.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	Period = 30
	Digits = 6
	// Skew accepts the code of one step before and after the current one, for
	// clocks that drift and codes typed near the end of their step.
	Skew = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random 160-bit secret (RFC 4226 recommends 160 bits).
func NewSecret() ([]byte, error) {
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	return secret, nil
}

// Encode is the secret as typed into an authenticator app.
func Encode(secret []byte) string {
	return encoding.EncodeToString(secret)
}

// URI is the otpauth:// URI an authenticator app reads from a QR code.
func URI(issuer, account string, secret []byte) string {
	label := url.PathEscape(issuer + ":" + account)
	query := url.Values{"secret": {Encode(secret)}, "issuer": {issuer}, "algorithm": {"SHA1"},
		"digits": {fmt.Sprint(Digits)}, "period": {fmt.Sprint(Period)}}
	return "otpauth://totp/" + label + "?" + query.Encode()
}

// Step is the time step a moment belongs to.
func Step(t time.Time) int64 {
	return t.Unix() / Period
}

// Code is the one-time password of a step.
func Code(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", Digits, value%1000000)
}

// Verify checks code against the steps around t and returns the step it
// matched. The caller must refuse a step that was already used, so a code
// cannot be replayed.
func Verify(secret []byte, code string, t time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != Digits || len(secret) == 0 {
		return 0, false
	}
	now := Step(t)
	matched, found := int64(0), 0
	for step := now - Skew; step <= now+Skew; step++ {
		// Every candidate is compared, so timing does not reveal which one matched.
		if subtle.ConstantTimeCompare([]byte(Code(secret, step)), []byte(code)) == 1 {
			matched, found = step, 1
		}
	}
	return matched, found == 1
}
