package utils

import (
	"regexp"
	"testing"
)

func TestGenerateInvoiceNumber(t *testing.T) {
	pattern := regexp.MustCompile(`^INV-\d{8}-[a-z0-9]{8}$`)
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		number := GenerateInvoiceNumber()
		if !pattern.MatchString(number) {
			t.Fatalf("invalid invoice number %q", number)
		}
		if seen[number] {
			t.Fatalf("duplicate invoice number %q", number)
		}
		seen[number] = true
	}
}
