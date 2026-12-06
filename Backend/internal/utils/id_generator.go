package utils

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ParseID(value string) (string, error) {
	if !uuidPattern.MatchString(value) {
		return "", fmt.Errorf("invalid UUID")
	}
	return strings.ToLower(value), nil
}

func IsID(value string) bool {
	return uuidPattern.MatchString(value)
}

func GenerateInvoiceNumber() string {
	return fmt.Sprintf("INV-%s-%s", time.Now().Format("20060102"), randomString(8))
}

// randomString draws from crypto/rand: invoice numbers are shown to customers
// and must not be predictable from earlier ones.
func randomString(length int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	limit := big.NewInt(int64(len(chars)))
	result := make([]byte, length)
	for i := range result {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			// crypto/rand does not fail on supported platforms; an invoice
			// number must never fall back to a predictable one.
			panic("crypto/rand unavailable: " + err.Error())
		}
		result[i] = chars[n.Int64()]
	}
	return string(result)
}
