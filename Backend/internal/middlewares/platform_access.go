package middlewares

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/platformaccess"
	"pay-langgan/internal/utils"
)

// PlatformStatusFunc returns a business's PayLanggan subscription status.
type PlatformStatusFunc func(ctx context.Context, businessID string) (string, error)

// platformWriteAllowed lists the changes an inactive business may still make:
// paying PayLanggan, signing out, and marking webhook logs and activity as
// seen, plus the invoice appearance preview, a POST that saves nothing.
// Reading (and therefore exporting) is never blocked.
func platformWriteAllowed(path string) bool {
	return strings.HasPrefix(path, "/api/v1/platform/") || path == "/api/v1/logout" ||
		path == "/api/v1/settings/webhook-logs/seen" || path == "/api/v1/audit-logs/seen" ||
		path == "/api/v1/invoice-appearance/preview"
}

// RequirePlatformWritable makes the dashboard read-only for a business whose
// PayLanggan subscription is inactive: every request that changes data is
// refused with error code platform_inactive, except the ones in
// platformWriteAllowed. Super Admin requests are not affected.
func RequirePlatformWritable(status PlatformStatusFunc) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			method := c.Request().Method
			if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions ||
				!models.IsTenantRole(GetRole(c)) || GetBusinessID(c) == "" || platformWriteAllowed(c.Path()) {
				return next(c)
			}
			current, err := status(c.Request().Context(), GetBusinessID(c))
			if err != nil {
				slog.Error("platform status check failed", "error", err)
				return utils.InternalError(c, "Status langganan PayLanggan belum dapat diperiksa. Coba lagi beberapa saat lagi.")
			}
			if !platformaccess.Writable(current) {
				return c.JSON(http.StatusForbidden, models.APIResponse{Success: false,
					Message: platformaccess.InactiveMessage, Error: platformaccess.ErrorCode})
			}
			return next(c)
		}
	}
}
