package payment

import (
	"regexp"
	"testing"
)

// Xendit rejects session IDs longer than 27 characters with a 400, which would
// leave every Xendit gateway unverified.
func TestXenditProbeSessionIDShape(t *testing.T) {
	id := xenditProbeSessionID([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 255})
	if id != "ps-000102030405060708090aff" {
		t.Fatalf("unexpected probe %q", id)
	}
	if len(id) != 27 || !regexp.MustCompile(`^ps-[0-9a-f]{24}$`).MatchString(id) {
		t.Fatalf("probe %q does not look like a Xendit session ID", id)
	}
}
