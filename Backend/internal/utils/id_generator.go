package utils

import (
	"fmt"
	"math/rand"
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

func randomString(length int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, length)
	for i := range result {
		result[i] = chars[rand.Intn(len(chars))]
	}
	return string(result)
}
