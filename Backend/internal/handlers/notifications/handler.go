// Package notifications serves the counts behind the dashboard sidebar's
// numbers and marks the Aktivitas page as read.
package notifications

import (
	"errors"
	"log/slog"
	"time"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	notificationsvc "pay-langgan/internal/services/notifications"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	Service *notificationsvc.Service
}

// Counts serves GET /notifications/counts.
func (h *Handler) Counts(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	counts, err := h.Service.Counts(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), models.Role(middlewares.GetRole(c)))
	if err != nil {
		return respondError(c, err)
	}
	return utils.Success(c, "Jumlah notifikasi", counts)
}

// MarkActivitySeen serves POST /audit-logs/seen {"seen_through": "..."}.
func (h *Handler) MarkActivitySeen(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	var request struct {
		SeenThrough time.Time `json:"seen_through"`
	}
	if err := c.Bind(&request); err != nil {
		return utils.BadRequest(c, "Waktu tidak valid.")
	}
	counts, err := h.Service.MarkActivitySeen(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), models.Role(middlewares.GetRole(c)), request.SeenThrough)
	if err != nil {
		return respondError(c, err)
	}
	return utils.Success(c, "Aktivitas ditandai sudah dilihat", counts)
}

func respondError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, utils.ErrUnauthorized):
		return utils.Unauthorized(c, "Sesi tidak valid.")
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, "Waktu tidak valid.")
	default:
		slog.Error("notification counts failed", "error", err)
		return utils.InternalError(c, "Notifikasi belum dapat dimuat.")
	}
}
