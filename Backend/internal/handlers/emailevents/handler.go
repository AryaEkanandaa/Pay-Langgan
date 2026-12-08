// Package emailevents receives mail provider events (Amazon SES via SNS).
package emailevents

import (
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"

	"pay-langgan/internal/services/suppression"
	"pay-langgan/internal/utils"
)

// Handler serves POST /api/v1/webhooks/email/ses (routed to the worker pool).
type Handler struct {
	Service *suppression.Service
}

// SES records bounces and complaints. Unverified requests get 400 and are
// not stored; SNS retries deliveries that fail with 5xx.
func (h *Handler) SES(c echo.Context) error {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, (256<<10)+1))
	if err != nil || len(body) > 256<<10 {
		return utils.BadRequest(c, "Notifikasi tidak valid.")
	}
	count, err := h.Service.HandleSNS(c.Request().Context(), body)
	switch {
	case errors.Is(err, suppression.ErrNotConfigured):
		return utils.NotFound(c, "Data tidak ditemukan.")
	case errors.Is(err, suppression.ErrInvalid):
		return utils.BadRequest(c, "Notifikasi tidak valid.")
	case err != nil:
		log.Printf("ses notification failed: %v", err)
		return utils.Error(c, http.StatusServiceUnavailable, "notification not processed")
	}
	if count > 0 {
		log.Printf("ses notification: %d address(es) suppressed", count)
	}
	return c.NoContent(http.StatusNoContent)
}
