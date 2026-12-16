// Package emailevents receives mail provider events (Amazon SES via SNS, Brevo).
package emailevents

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"

	"pay-langgan/internal/services/suppression"
	"pay-langgan/internal/utils"
)

// Handler serves POST /api/v1/webhooks/email/{ses,brevo} (routed to the
// worker pool).
type Handler struct {
	Service *suppression.Service
}

// SES records bounces and complaints. Unverified requests get 400 and are
// not stored; SNS retries deliveries that fail with 5xx.
func (h *Handler) SES(c echo.Context) error {
	return receive(c, "ses", h.Service.HandleSNS)
}

// Brevo records hard bounces, invalid addresses and spam reports. Brevo sends
// the token from BREVO_WEBHOOK_TOKEN as "Authorization: Bearer <token>".
func (h *Handler) Brevo(c echo.Context) error {
	return receive(c, "brevo", func(ctx context.Context, body []byte) (int, error) {
		return h.Service.HandleBrevo(ctx, c.Request().Header.Get(echo.HeaderAuthorization), body)
	})
}

func receive(c echo.Context, provider string, handle func(context.Context, []byte) (int, error)) error {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, (256<<10)+1))
	if err != nil || len(body) > 256<<10 {
		return utils.BadRequest(c, "Notifikasi tidak valid.")
	}
	count, err := handle(c.Request().Context(), body)
	switch {
	case errors.Is(err, suppression.ErrNotConfigured):
		return utils.NotFound(c, "Data tidak ditemukan.")
	case errors.Is(err, suppression.ErrUnauthorized):
		return utils.Error(c, http.StatusUnauthorized, "Token webhook tidak valid.")
	case errors.Is(err, suppression.ErrInvalid):
		return utils.BadRequest(c, "Notifikasi tidak valid.")
	case err != nil:
		log.Printf("%s notification failed: %v", provider, err)
		return utils.Error(c, http.StatusServiceUnavailable, "notification not processed")
	}
	if count > 0 {
		log.Printf("%s notification: %d address(es) suppressed", provider, count)
	}
	return c.NoContent(http.StatusNoContent)
}
