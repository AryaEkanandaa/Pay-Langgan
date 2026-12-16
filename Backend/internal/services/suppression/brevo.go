package suppression

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"strings"
)

// ErrUnauthorized is returned when a Brevo webhook carries a wrong token.
var ErrUnauthorized = fmt.Errorf("invalid webhook token")

// brevoEvent is the part of a Brevo transactional webhook used here.
type brevoEvent struct {
	Event string `json:"event"`
	Email string `json:"email"`
}

// BrevoAddress returns the address to suppress and the reason. Only permanent
// failures and spam reports count: soft_bounce and deferred are temporary, and
// blocked means Brevo itself refused an address it already knows.
func BrevoAddress(body []byte) (string, string, error) {
	var event brevoEvent
	if err := json.Unmarshal(body, &event); err != nil || event.Event == "" {
		return "", "", fmt.Errorf("%w: Brevo event", ErrInvalid)
	}
	reason := ""
	switch event.Event {
	case "hard_bounce", "invalid_email":
		reason = "bounce"
	case "spam":
		reason = "complaint"
	default:
		return "", "", nil
	}
	email, ok := normalizeAddress(event.Email)
	if !ok {
		return "", "", nil
	}
	return email, reason, nil
}

// HandleBrevo checks the bearer token (BREVO_WEBHOOK_TOKEN) and records one
// Brevo event. It returns the number of addresses suppressed.
func (s *Service) HandleBrevo(ctx context.Context, authorization string, body []byte) (int, error) {
	if s.BrevoToken == "" {
		return 0, ErrNotConfigured
	}
	scheme, token, _ := strings.Cut(strings.TrimSpace(authorization), " ")
	// Hashing first keeps the comparison independent of the token length.
	got, want := sha256.Sum256([]byte(strings.TrimSpace(token))), sha256.Sum256([]byte(s.BrevoToken))
	if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return 0, ErrUnauthorized
	}
	email, reason, err := BrevoAddress(body)
	if err != nil || email == "" {
		return 0, err
	}
	return s.suppress(ctx, []string{email}, reason, "brevo")
}
