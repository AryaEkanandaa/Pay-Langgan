package utils

import (
	"net"
	"net/http"
)

// ClientIP is the peer address of the request. Forwarding headers are not
// trusted: there is no reverse proxy in front of the API yet.
func ClientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if parsed := net.ParseIP(ip); parsed != nil {
		return parsed.String()
	}
	return "unknown-peer"
}
