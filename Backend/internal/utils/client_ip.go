package utils

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
)

// trustedProxies holds the networks set by SetTrustedProxies. Empty means
// no proxy is trusted and X-Forwarded-For is ignored.
var trustedProxies atomic.Pointer[[]*net.IPNet]

// ParseTrustedProxies reads TRUSTED_PROXIES: a comma-separated list of CIDR
// ranges or single addresses (e.g. "10.0.0.0/8, 192.0.2.10").
func ParseTrustedProxies(value string) ([]*net.IPNet, error) {
	var networks []*net.IPNet
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "/") {
			ip := net.ParseIP(entry)
			if ip == nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP address or CIDR range", entry)
			}
			bits := 128
			if ip.To4() != nil {
				ip, bits = ip.To4(), 32
			}
			networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP address or CIDR range", entry)
		}
		networks = append(networks, network)
	}
	return networks, nil
}

// SetTrustedProxies sets the proxies whose X-Forwarded-For entries ClientIP
// believes. It is called once at startup.
func SetTrustedProxies(networks []*net.IPNet) {
	copied := append([]*net.IPNet(nil), networks...)
	trustedProxies.Store(&copied)
}

func isTrustedProxy(ip net.IP) bool {
	networks := trustedProxies.Load()
	if networks == nil {
		return false
	}
	for _, network := range *networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP is the address rate limits and logs attribute a request to.
//
// By default it is the TCP peer. When the peer is a trusted proxy, the
// X-Forwarded-For chain is read from the right, the end proxies append to,
// and the first address that is not a trusted proxy is the client. Entries
// left of it were written by the client and are never used, so a client
// cannot pick its own address.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer == nil {
		return "unknown-peer"
	}
	client := peer
	if isTrustedProxy(peer) {
		hops := forwardedFor(r)
		for i := len(hops) - 1; i >= 0; i-- {
			hop := net.ParseIP(hops[i])
			if hop == nil {
				// A malformed entry ends the chain; the last trusted hop
				// is the best address left.
				break
			}
			client = hop
			if !isTrustedProxy(hop) {
				break
			}
		}
	}
	return client.String()
}

// forwardedFor joins every X-Forwarded-For header in order into one list.
func forwardedFor(r *http.Request) []string {
	var hops []string
	for _, header := range r.Header.Values("X-Forwarded-For") {
		for _, hop := range strings.Split(header, ",") {
			hops = append(hops, strings.TrimSpace(hop))
		}
	}
	return hops
}
