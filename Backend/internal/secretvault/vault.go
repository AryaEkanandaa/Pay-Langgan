// Package secretvault encrypts secrets stored in the database (payment
// gateway credentials, TOTP secrets) with AES-256-GCM.
//
// A sealed value is
//
//	0xB7 | key version | 12-byte nonce | ciphertext+tag
//
// and its additional authenticated data names the purpose, the key version
// and the row the value belongs to (for example the business ID). A value
// copied to another business, or relabelled with another key version, does
// not open.
//
// Keys rotate by version: the current key seals, earlier keys are kept only
// to open what they sealed, until Backend/.tmp/vault-rekey-migration has
// sealed it again with the current key.
package secretvault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Purposes. The purpose is part of the authenticated data, so a value sealed
// for one purpose never opens as another.
const (
	PaymentGateway = "payment-gateway"
	TOTP           = "totp"
)

const magic = 0xB7

var ErrUnavailable = errors.New("secret encryption is not configured")

type Vault struct {
	current byte
	keys    map[byte]cipher.AEAD
	// legacy opens values sealed before key versions existed (nonce |
	// ciphertext, no authenticated data). They were sealed with key 1.
	legacy cipher.AEAD
}

// New builds a vault from the current key (base64, 32 bytes), its version
// (1-255) and earlier keys still needed to open old values, written as
// "version:base64key" separated by commas.
func New(currentKey string, currentVersion int, previousKeys string) (*Vault, error) {
	if strings.TrimSpace(currentKey) == "" {
		return nil, ErrUnavailable
	}
	if currentVersion < 1 || currentVersion > 255 {
		return nil, errors.New("encryption key version must be between 1 and 255")
	}
	v := &Vault{current: byte(currentVersion), keys: map[byte]cipher.AEAD{}}
	aead, err := parseKey(currentKey)
	if err != nil {
		return nil, err
	}
	v.keys[v.current] = aead
	for _, entry := range strings.Split(previousKeys, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		versionText, key, ok := strings.Cut(entry, ":")
		version, err := strconv.Atoi(strings.TrimSpace(versionText))
		if !ok || err != nil || version < 1 || version > 255 {
			return nil, errors.New("previous encryption keys must be written as version:base64key")
		}
		if _, used := v.keys[byte(version)]; used {
			return nil, fmt.Errorf("encryption key version %d is listed twice", version)
		}
		aead, err := parseKey(key)
		if err != nil {
			return nil, fmt.Errorf("previous encryption key %d: %w", version, err)
		}
		v.keys[byte(version)] = aead
	}
	v.legacy = v.keys[1]
	return v, nil
}

func parseKey(encoded string) (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(key) != 32 {
		return nil, errors.New("encryption key must be a base64-encoded 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// CurrentVersion is the version new values are sealed with.
func (v *Vault) CurrentVersion() int {
	return int(v.current)
}

func additionalData(purpose string, version byte, subject string) []byte {
	return []byte("paylanggan/" + purpose + "/v" + strconv.Itoa(int(version)) + "/" + subject)
}

// Seal encrypts plaintext for purpose and subject (the owning row's ID).
func (v *Vault) Seal(purpose, subject string, plaintext []byte) ([]byte, error) {
	if v == nil || v.keys[v.current] == nil {
		return nil, ErrUnavailable
	}
	if purpose == "" || subject == "" {
		return nil, errors.New("sealed secrets need a purpose and a subject")
	}
	aead := v.keys[v.current]
	out := make([]byte, 2+aead.NonceSize(), 2+aead.NonceSize()+len(plaintext)+aead.Overhead())
	out[0], out[1] = magic, v.current
	if _, err := io.ReadFull(rand.Reader, out[2:]); err != nil {
		return nil, fmt.Errorf("create encryption nonce: %w", err)
	}
	return aead.Seal(out, out[2:], plaintext, additionalData(purpose, v.current, subject)), nil
}

// Open decrypts a value sealed for purpose and subject. current reports
// whether it was sealed with the current key in the current format; when it
// is false the value should be sealed again (vault-rekey-migration).
func (v *Vault) Open(purpose, subject string, sealed []byte) (plaintext []byte, current bool, err error) {
	if v == nil || len(v.keys) == 0 {
		return nil, false, ErrUnavailable
	}
	if len(sealed) >= 2 && sealed[0] == magic {
		if aead := v.keys[sealed[1]]; aead != nil && len(sealed) >= 2+aead.NonceSize() {
			nonce := sealed[2 : 2+aead.NonceSize()]
			plain, openErr := aead.Open(nil, nonce, sealed[2+aead.NonceSize():], additionalData(purpose, sealed[1], subject))
			if openErr == nil {
				return plain, sealed[1] == v.current, nil
			}
		}
	}
	// A legacy value starts with a random nonce, which may happen to begin
	// with the marker byte, so it is tried whenever the format above fails.
	// Only payment credentials were ever stored that way.
	if purpose == PaymentGateway && v.legacy != nil && len(sealed) >= v.legacy.NonceSize() {
		nonce := sealed[:v.legacy.NonceSize()]
		if plain, openErr := v.legacy.Open(nil, nonce, sealed[v.legacy.NonceSize():], nil); openErr == nil {
			return plain, false, nil
		}
	}
	return nil, false, errors.New("could not decrypt the stored secret")
}

// Describe names the format of a stored value without decrypting it, for
// reports: "v<version>" or "legacy".
func Describe(sealed []byte) string {
	if len(sealed) >= 2 && sealed[0] == magic {
		return "v" + strconv.Itoa(int(sealed[1]))
	}
	return "legacy"
}
