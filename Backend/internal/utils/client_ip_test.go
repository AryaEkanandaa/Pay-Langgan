package utils

import (
	"net/http/httptest"
	"testing"
)

func trustProxies(t *testing.T, value string) {
	t.Helper()
	networks, err := ParseTrustedProxies(value)
	if err != nil {
		t.Fatal(err)
	}
	SetTrustedProxies(networks)
	t.Cleanup(func() { SetTrustedProxies(nil) })
}

func clientIP(remote string, forwarded ...string) string {
	req := httptest.NewRequest("POST", "/", nil)
	req.RemoteAddr = remote
	for _, value := range forwarded {
		req.Header.Add("X-Forwarded-For", value)
	}
	return ClientIP(req)
}

func TestClientIPIgnoresForwardingHeadersByDefault(t *testing.T) {
	SetTrustedProxies(nil)
	for addr, want := range map[string]string{
		"198.51.100.7:4000": "198.51.100.7",
		"[2001:db8::1]:443": "2001:db8::1",
		"not-an-address":    "unknown-peer",
	} {
		if got := clientIP(addr, "203.0.113.1"); got != want {
			t.Fatalf("%s: %s", addr, got)
		}
	}
}

func TestClientIPBehindTrustedProxies(t *testing.T) {
	trustProxies(t, "10.0.0.0/8, 192.0.2.10, 2001:db8:ffff::/48")
	for _, tc := range []struct {
		name, remote string
		forwarded    []string
		want         string
	}{
		{"one proxy", "10.1.2.3:80", []string{"203.0.113.5"}, "203.0.113.5"},
		// The client wrote 1.1.1.1 itself; the proxy appended the real peer.
		{"spoofed left entry", "10.1.2.3:80", []string{"1.1.1.1, 203.0.113.5"}, "203.0.113.5"},
		{"proxy chain", "10.1.2.3:80", []string{"203.0.113.5, 192.0.2.10"}, "203.0.113.5"},
		{"headers in order", "10.1.2.3:80", []string{"1.1.1.1", "203.0.113.5, 10.9.9.9"}, "203.0.113.5"},
		{"no header", "10.1.2.3:80", nil, "10.1.2.3"},
		{"only proxies", "10.1.2.3:80", []string{"10.0.0.1"}, "10.0.0.1"},
		{"malformed entry", "10.1.2.3:80", []string{"203.0.113.5, garbage"}, "10.1.2.3"},
		{"single address entry", "192.0.2.10:80", []string{"203.0.113.6"}, "203.0.113.6"},
		{"ipv6 proxy", "[2001:db8:ffff::1]:80", []string{"2001:db8::7"}, "2001:db8::7"},
		// A peer outside the list cannot choose its address.
		{"untrusted peer", "198.51.100.7:80", []string{"203.0.113.5"}, "198.51.100.7"},
		{"near miss", "192.0.2.11:80", []string{"203.0.113.5"}, "192.0.2.11"},
	} {
		if got := clientIP(tc.remote, tc.forwarded...); got != tc.want {
			t.Fatalf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestParseTrustedProxies(t *testing.T) {
	if networks, err := ParseTrustedProxies(" "); err != nil || len(networks) != 0 {
		t.Fatalf("empty list: %v %v", networks, err)
	}
	if networks, err := ParseTrustedProxies("10.0.0.0/8,,::1"); err != nil || len(networks) != 2 {
		t.Fatalf("valid list: %v %v", networks, err)
	}
	for _, bad := range []string{"10.0.0.0/33", "proxy.internal", "10.0.0.0/8; 192.0.2.1"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
