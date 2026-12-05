package utils

import (
	"net/url"
	"regexp"
	"strings"
)

// Redacted replaces a secret in a logged request URI.
const Redacted = "REDACTED"

// tokenRoutes are API path segments followed by a bearer secret: anyone who
// reads the logged path could open the checkout, invoice, unsubscribe link
// or post webhooks.
var tokenRoutes = map[string]bool{
	"checkout":          true, // /api/v1/checkout/<token or trial_token>/...
	"invoice-emails":    true, // /api/v1/invoice-emails/<token>/...
	"email-unsubscribe": true, // /api/v1/email-unsubscribe/<token>
	"business-gateways": true, // /api/v1/webhooks/business-gateways/<webhookID>
}

// tokenLike matches a segment that looks like a generated secret (long and
// URL-safe), so a token route added later is still hidden. Public IDs that
// are not secrets (UUIDs, pl_site_..., pl_plan_...) are kept for debugging.
var (
	tokenLike = regexp.MustCompile(`^[A-Za-z0-9_-]{32,}$`)
	uuidLike  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// safeQueryKeys are query parameters whose values are logged as they are.
// Every other value is replaced: it may be a coupon code, a search term
// holding an email address, or a token added later.
var safeQueryKeys = map[string]bool{
	"page": true, "limit": true, "status": true, "provider": true, "kind": true,
	"granularity": true, "from": true, "to": true,
}

// RedactPath hides bearer secrets in a request path.
func RedactPath(path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if segment == "" {
			continue
		}
		if i > 0 && tokenRoutes[segments[i-1]] {
			segments[i] = Redacted
			continue
		}
		if strings.HasPrefix(segment, "trial_") {
			segments[i] = Redacted
			continue
		}
		if tokenLike.MatchString(segment) && !uuidLike.MatchString(segment) &&
			!strings.HasPrefix(segment, "pl_site_") && !strings.HasPrefix(segment, "pl_plan_") {
			segments[i] = Redacted
		}
	}
	return strings.Join(segments, "/")
}

// RedactQuery keeps the keys of a raw query string and hides the values of
// keys outside safeQueryKeys. An unreadable query is hidden entirely.
func RedactQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return Redacted
	}
	for key, list := range values {
		if safeQueryKeys[key] {
			continue
		}
		for i := range list {
			list[i] = Redacted
		}
	}
	return values.Encode()
}

// RedactURI is RedactPath and RedactQuery for a path and raw query, joined
// as a request URI. Fragments never reach the server.
func RedactURI(path, rawQuery string) string {
	uri := RedactPath(path)
	if query := RedactQuery(rawQuery); query != "" {
		uri += "?" + query
	}
	return uri
}
