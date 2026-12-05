package utils

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPIgnoresForwardingHeaders(t *testing.T) {
	for addr, want := range map[string]string{
		"198.51.100.7:4000": "198.51.100.7",
		"[2001:db8::1]:443": "2001:db8::1",
		"not-an-address":    "unknown-peer",
	} {
		req := httptest.NewRequest("POST", "/", nil)
		req.RemoteAddr = addr
		req.Header.Set("X-Forwarded-For", "203.0.113.1")
		if got := ClientIP(req); got != want {
			t.Fatalf("%s: %s", addr, got)
		}
	}
}
