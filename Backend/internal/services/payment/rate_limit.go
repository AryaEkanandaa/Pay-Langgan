package payment

import (
	"context"
	"time"

	"pay-langgan/internal/services/ratelimit"
)

// Shared by all API instances. Only hashed identifiers are stored.
func (s *CheckoutService) AllowCheckoutRequest(ctx context.Context, key string, limit int) (bool, error) {
	return ratelimit.Allow(ctx, s.db, key, limit, time.Minute)
}
